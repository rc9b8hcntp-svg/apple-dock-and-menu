//go:build windows

package main

// Animation de démarrage façon Mac : tout l'écran devient noir, le logo de Lumen
// apparaît au centre avec une barre de progression, puis le noir s'efface pendant
// que la barre des menus et le Dock glissent à l'écran. Un clic la passe.
// Le minutage est dans internal/bootanim.

import (
	"syscall"
	"time"
	"unsafe"

	"menuwin/internal/bootanim"
)

const (
	bootClass   = "MenuWindowsBoot"
	bootTimerID = 1
)

var (
	pExcludeClipRect = gdi32.NewProc("ExcludeClipRect")

	boot struct {
		hwnd    uintptr
		start   time.Time
		frame   bootanim.Frame
		box     rect // zone du logo et de la barre, seule redessinée
		classOK bool
	}
)

// bootSlide : de combien la barre des menus et le Dock sont encore hors de l'écran (1 : entièrement).
func bootSlide() float64 {
	if boot.hwnd == 0 {
		return 0
	}
	return boot.frame.Slide
}

// bootCovering : l'écran de démarrage est affiché.
func bootCovering() bool { return boot.hwnd != 0 }

// bootStart affiche l'écran noir et lance l'animation.
func bootStart() {
	if !cfg.BootAnim || boot.hwnd != 0 || fullscreenBusy() { // jamais par-dessus un jeu en plein écran
		return
	}
	hInst, _, _ := pGetModuleHandle.Call(0)
	if !boot.classOK {
		wc := wndClassEx{WndProc: syscall.NewCallback(bootProc), Instance: hInst, ClassName: utf16(bootClass)}
		wc.Size = uint32(unsafe.Sizeof(wc))
		pRegisterClassEx.Call(uintptr(unsafe.Pointer(&wc)))
		boot.classOK = true
	}
	metric := func(i uintptr) int32 {
		v, _, _ := pGetSystemMetrics.Call(i)
		return int32(v)
	}
	// Tout le bureau virtuel (tous les écrans) ; le logo est au centre de l'écran principal.
	vx, vy := metric(76 /*SM_XVIRTUALSCREEN*/), metric(77)
	vw, vh := metric(78 /*SM_CXVIRTUALSCREEN*/), metric(79)
	cx, cy := metric(smCxScreen)/2-vx, metric(smCyScreen)/2-vy
	boot.box = rect{cx - sc(130), cy - sc(110), cx + sc(130), cy + sc(130)}

	boot.frame = bootanim.At(0)
	h, _, _ := pCreateWindowEx.Call(wsExLayered|wsExTopmost|wsExToolwin|wsExNoActive,
		ptr(utf16(bootClass)), ptr(utf16(t.appTitle)), wsPopup,
		uintptr(vx), uintptr(vy), uintptr(vw), uintptr(vh), 0, 0, hInst, 0)
	if h == 0 {
		return
	}
	boot.hwnd = h
	pSetLayeredWindowAttributes.Call(h, 0, 255, lwaAlpha)

	// La barre des menus et le Dock attendent hors de l'écran.
	barPlaceSlid()
	dockPaint()

	pShowWindow.Call(h, swShowNoActivate)
	pSetWindowPos.Call(h, ^uintptr(0) /*HWND_TOPMOST*/, 0, 0, 0, 0, swpNoMove|swpNoSize|swpNoActivate)
	boot.start = time.Now()
	pSetTimer.Call(h, bootTimerID, 15, 0)
}

func bootTick() {
	boot.frame = bootanim.At(time.Since(boot.start))
	if boot.frame.Done {
		bootFinish()
		return
	}
	pSetLayeredWindowAttributes.Call(boot.hwnd, 0, uintptr(255*boot.frame.Cover+0.5), lwaAlpha)
	pInvalidateRect.Call(boot.hwnd, uintptr(unsafe.Pointer(&boot.box)), 0)
	if boot.frame.Cover < 1 && boot.frame.Slide < 1 {
		barPlaceSlid()
		dockPaint()
	}
}

// bootFinish retire l'écran de démarrage et remet la barre et le Dock à leur place.
func bootFinish() {
	if boot.hwnd == 0 {
		return
	}
	h := boot.hwnd
	boot.hwnd = 0
	pKillTimer.Call(h, bootTimerID)
	pDestroyWindow.Call(h)
	positionBar(barHwnd)
	dockBackdropUpdate(true)
	dockPaint()
	if barHwnd != 0 {
		invalidate(barHwnd)
	}
}

func bootProc(hwnd, message, wparam, lparam uintptr) uintptr {
	switch uint32(message) {
	case wmEraseBkgnd:
		return 1
	case wmPaint:
		paintBoot(hwnd)
		return 0
	case wmTimer:
		bootTick()
		return 0
	case wmSetCursor:
		pSetCursor.Call(0) // pas de pointeur pendant le démarrage, comme sur un Mac
		return 1
	case wmLButtonDown, wmRButtonDown:
		bootFinish()
		return 0
	}
	r, _, _ := pDefWindowProc.Call(hwnd, message, wparam, lparam)
	return r
}

func paintBoot(hwnd uintptr) {
	var ps paintStruct
	hdc, _, _ := pBeginPaint.Call(hwnd, uintptr(unsafe.Pointer(&ps)))
	defer pEndPaint.Call(hwnd, uintptr(unsafe.Pointer(&ps)))

	// Le logo et la barre sont composés en mémoire (sans scintillement).
	b := boot.box
	w, h := b.Right-b.Left, b.Bottom-b.Top
	mem, _, _ := pCreateCompatDC.Call(hdc)
	bmp, _, _ := pCreateCompatBmp.Call(hdc, uintptr(w), uintptr(h))
	old, _, _ := pSelectObject.Call(mem, bmp)
	fillColor(mem, rect{0, 0, w, h}, rgb(0, 0, 0))
	drawBootLogo(mem, w/2, h/2-sc(10), boot.frame.Logo) // au centre de l’écran
	drawBootBar(mem, w/2, h/2+sc(90))
	pBitBlt.Call(hdc, uintptr(b.Left), uintptr(b.Top), uintptr(w), uintptr(h), mem, 0, 0, srcCopy)
	pSelectObject.Call(mem, old)
	pDeleteObject.Call(bmp)
	pDeleteDC.Call(mem)

	// Le reste de l'écran est noir.
	pExcludeClipRect.Call(hdc, uintptr(b.Left), uintptr(b.Top), uintptr(b.Right), uintptr(b.Bottom))
	var cr rect
	pGetClientRect.Call(hwnd, uintptr(unsafe.Pointer(&cr)))
	fillColor(hdc, cr, rgb(0, 0, 0))
}

// drawBootLogo dessine le logo de Lumen en blanc (fenêtre, lumière et Dock), centré en (cx, cy).
func drawBootLogo(hdc uintptr, cx, cy int32, alpha float64) {
	black := rgb(0, 0, 0)
	white := blendColor(black, rgb(255, 255, 255), alpha)
	at := func(x0, y0, x1, y1 float64) rect { // coordonnées dans un carré de 100 × 100
		return rect{cx + sc(x0-50), cy + sc(y0-50), cx + sc(x1-50), cy + sc(y1-50)}
	}
	fillRR(hdc, at(0, 0, 100, 100), sc(44), white)
	fillColor(hdc, at(0, 20, 100, 24), black) // barre des menus
	for _, x := range []float64{12, 21, 30} {
		fillEllipse(hdc, at(x, 9, x+6, 15), black)
	}
	fillEllipse(hdc, at(30, 33, 70, 73), black)   // la lumière
	fillRR(hdc, at(22, 80, 78, 90), sc(8), black) // le Dock
}

// drawBootBar dessine la barre de progression, centrée en (cx, cy).
func drawBootBar(hdc uintptr, cx, cy int32) {
	a := boot.frame.Bar
	if a <= 0 {
		return
	}
	black := rgb(0, 0, 0)
	half, th := sc(100), sc(6)
	r := rect{cx - half, cy - th/2, cx + half, cy - th/2 + th}
	fillRR(hdc, r, th, blendColor(black, rgb(72, 72, 74), a))
	fw := int32(float64(r.Right-r.Left)*boot.frame.Progress + 0.5)
	if fw > 0 {
		if fw < th {
			fw = th
		}
		fillRR(hdc, rect{r.Left, r.Top, r.Left + fw, r.Bottom}, th, blendColor(black, rgb(255, 255, 255), a))
	}
}
