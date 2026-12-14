//go:build windows

package main

// Logo de démarrage de Windows : Lumen remplace le logo affiché à l'allumage du PC
// par le sien, avec HackBGRT (https://github.com/Metabolix/HackBGRT, licence MIT),
// livré dans l'installateur de Lumen (dossier « hackbgrt ») : rien à télécharger.
//
// Toute l'opération se fait dans une seconde copie de lumen.exe lancée en
// administrateur (argument --logo-demarrage), après confirmation.

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
)

const (
	bootLogoArg     = "--logo-demarrage"
	bootLogoInstall = "installer"
	bootLogoRemove  = "retirer"

	mbOK          = 0x0
	mbOKCancel    = 0x1
	mbIconError   = 0x10
	mbIconWarning = 0x30
	mbIconInfo    = 0x40
	mbDefButton2  = 0x100
	mbTopmost     = 0x40000
	idOK          = 1
)

var pMessageBox = user32.NewProc("MessageBoxW")

// askBootLogo relance Lumen en administrateur pour installer ou retirer le logo.
func askBootLogo(action string) {
	exe, err := os.Executable()
	if err != nil {
		return
	}
	pShellExecute.Call(0, ptr(utf16("runas")), ptr(utf16(exe)), ptr(utf16(bootLogoArg+" "+action)), 0, 1)
}

func bootLogoBox(text string, flags uintptr) uintptr {
	r, _, _ := pMessageBox.Call(0, ptr(utf16(text)), ptr(utf16(tr("Lumen : logo de démarrage", "Lumen: boot logo"))), flags|mbTopmost)
	return r
}

// bootLogoMain est tout le programme quand lumen.exe est lancé avec --logo-demarrage.
func bootLogoMain(action string) {
	loadConfig()
	applyLanguage()

	exe, err := os.Executable()
	if err != nil {
		return
	}
	dir := filepath.Join(filepath.Dir(exe), "hackbgrt")
	setup := filepath.Join(dir, "setup.exe")
	if !fileExists(setup) {
		bootLogoBox(tr("L’outil de logo de démarrage est absent. Installez Lumen avec le fichier .msi.",
			"The boot logo tool is missing. Install Lumen with the .msi file."), mbOK|mbIconError)
		return
	}

	switch action {
	case bootLogoInstall:
		warn := tr("Le logo Windows affiché à l’allumage va être remplacé par celui de Lumen.\n\n"+
			"Attention : cela modifie le démarrage du PC. En cas de problème, Windows peut ne plus démarrer.\n"+
			"• Ayez une clé USB de récupération.\n"+
			"• Le code PIN Windows et certains anti-triche de jeux peuvent cesser de fonctionner.\n"+
			"• Si le PC ne démarre plus : choisissez « Windows Boot Manager » dans le menu de démarrage du PC.\n\n"+
			"Continuer ?",
			"The Windows logo shown at power-on will be replaced by the Lumen logo.\n\n"+
				"Warning: this changes how the PC boots. If something goes wrong, Windows may not start.\n"+
				"• Keep a recovery USB drive.\n"+
				"• Windows PIN and some game anti-cheats may stop working.\n"+
				"• If the PC no longer starts: pick “Windows Boot Manager” in the PC’s boot menu.\n\n"+
				"Continue?")
		if bootLogoBox(warn, mbOKCancel|mbIconWarning|mbDefButton2) != idOK {
			return
		}
		if !bitLockerOff() {
			bootLogoBox(tr("BitLocker (ou « Chiffrement de l’appareil ») est activé, ou son état est illisible.\n\n"+
				"Notez votre clé de récupération, désactivez-le dans les Paramètres de Windows, attendez la fin du déchiffrement puis recommencez.\n\n"+
				"Rien n’a été modifié.",
				"BitLocker (or “Device encryption”) is on, or its state cannot be read.\n\n"+
					"Write down your recovery key, turn it off in Windows Settings, wait for decryption to finish, then try again.\n\n"+
					"Nothing was changed."), mbOK|mbIconError)
			return
		}
		// « allow-bitlocker » : HackBGRT ne sait pas lire l'état sur un Windows en français,
		// il vient d'être vérifié ci-dessus.
		if msg, ok := runSetup(setup, "allow-bitlocker", "disable", "install", "enable-bcdedit"); !ok {
			bootLogoBox(tr("L’installation a échoué :\n\n", "Installation failed:\n\n")+msg, mbOK|mbIconError)
			return
		}
		bootLogoBox(tr("Logo installé. PRENEZ CET ÉCRAN EN PHOTO avant de redémarrer.\n\n"+
			"Au premier redémarrage, si « Verification failed » s’affiche :\n"+
			"1. OK, puis appuyez vite sur une touche.\n"+
			"2. Enroll hash from disk.\n"+
			"3. Choisissez le disque, puis EFI, HackBGRT, grubx64.efi (ou grubaa64 / grubia32).\n"+
			"4. Continue, Yes, puis Reboot.\n\n"+
			"Avant de désinstaller Lumen, remettez d’abord le logo Windows depuis les Réglages.",
			"Logo installed. TAKE A PHOTO OF THIS SCREEN before restarting.\n\n"+
				"On the first restart, if “Verification failed” appears:\n"+
				"1. OK, then quickly press a key.\n"+
				"2. Enroll hash from disk.\n"+
				"3. Pick the disk, then EFI, HackBGRT, grubx64.efi (or grubaa64 / grubia32).\n"+
				"4. Continue, Yes, then Reboot.\n\n"+
				"Before uninstalling Lumen, restore the Windows logo from Settings first."), mbOK|mbIconInfo)

	case bootLogoRemove:
		if msg, ok := runSetup(setup, "uninstall"); !ok {
			bootLogoBox(tr("Le retrait a échoué :\n\n", "Removal failed:\n\n")+msg, mbOK|mbIconError)
			return
		}
		bootLogoBox(tr("Le logo Windows d’origine est rétabli.", "The original Windows logo is back."), mbOK|mbIconInfo)
	}
}

// bitLockerOff : vrai seulement si le disque système n'est pas protégé par BitLocker.
// « manage-bde -protectionaserrorlevel » répond 0 (protégé) ou 1 (non protégé), quelle que
// soit la langue de Windows.
func bitLockerOff() bool {
	win := os.Getenv("SystemRoot")
	tool := filepath.Join(win, `Sysnative\manage-bde.exe`) // Lumen 32 bits sur un Windows 64 bits
	if !fileExists(tool) {
		tool = filepath.Join(win, `System32\manage-bde.exe`)
	}
	drive := os.Getenv("SystemDrive")
	if drive == "" {
		drive = "C:"
	}
	c := exec.Command(tool, "-status", drive, "-protectionaserrorlevel")
	c.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: createNoWin}
	var exit *exec.ExitError
	return errors.As(c.Run(), &exit) && exit.ExitCode() == 1
}

// runSetup lance l'installateur de HackBGRT sans questions ; en cas d'échec, renvoie son message.
func runSetup(setup string, actions ...string) (string, bool) {
	c := exec.Command(setup, append([]string{"batch"}, actions...)...)
	c.Dir = filepath.Dir(setup)
	c.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: createNoWin}
	out, err := c.Output()
	if err == nil {
		return "", true
	}
	for _, line := range strings.Split(string(out), "\n") {
		if i := strings.Index(line, "rror:"); i >= 0 {
			return strings.TrimSpace(line), false
		}
	}
	return err.Error(), false
}
