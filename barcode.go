package main

import (
	"fmt"
	"image"

	"github.com/makiuchi-d/gozxing"
	"github.com/makiuchi-d/gozxing/aztec"
	"github.com/makiuchi-d/gozxing/datamatrix"
	"github.com/makiuchi-d/gozxing/oned"
	"github.com/makiuchi-d/gozxing/oned/rss"
	"github.com/makiuchi-d/gozxing/qrcode"
)

func decodeBarcode(img image.Image) (*gozxing.Result, error) {
	bitmap, err := gozxing.NewBinaryBitmapFromImage(img)
	if err != nil {
		return nil, fmt.Errorf("failed to prepare barcode image: %w", err)
	}
	hints := map[gozxing.DecodeHintType]interface{}{gozxing.DecodeHintType_TRY_HARDER: true}
	readers := []gozxing.Reader{qrcode.NewQRCodeReader(), datamatrix.NewDataMatrixReader(), aztec.NewAztecReader(), oned.NewMultiFormatUPCEANReader(hints), oned.NewCode128Reader(), oned.NewCode93Reader(), oned.NewCode39Reader(), oned.NewITFReader(), oned.NewCodaBarReader(), rss.NewRSS14Reader()}
	for _, reader := range readers {
		if result, err := reader.Decode(bitmap, hints); err == nil {
			return result, nil
		}
	}
	return nil, fmt.Errorf("no supported barcode found in selection")
}

func (e *wlEditor) showBarcodeResult() {
	if e.ocrStatus == ocrStatusCopying || !e.barcodeRecognized {
		return
	}
	text := []rune(e.barcodeText)
	e.setOCRNotice("Recognized code")
	e.ocrPreview = &ocrTextPreview{text: text, end: len(text), codeType: e.barcodeType}
	e.ocrStatus = ocrStatusReady
}

func (e *wlEditor) recognizeBarcode() {
	if e.sel.Empty() || e.ocrStatus == ocrStatusCopying {
		return
	}
	if e.barcodeRecognized {
		e.showBarcodeResult()
		return
	}
	e.barcodeOpen = true
	e.startBarcode()
}

func (e *wlEditor) startBarcode() {
	if e.barcodeBusy || e.done || e.display == nil || e.closed == nil {
		return
	}
	snapshot, _, ok := e.ocrSnapshot()
	if !ok {
		return
	}
	generation := e.ocrGen
	e.barcodeBusy = true
	type outcome struct {
		result *gozxing.Result
		err    error
	}
	done := make(chan outcome, 1)
	finish := func(out outcome) {
		e.barcodeBusy = false
		if e.done {
			return
		}
		if generation != e.ocrGen {
			if !e.sel.Empty() {
				retryGen := e.ocrGen
				e.after(ocrDebounceDelay, func() {
					if retryGen == e.ocrGen && !e.done {
						e.startBarcode()
					}
				})
			}
			return
		}
		e.barcodeRecognized = out.err == nil
		if out.err == nil {
			e.barcodeText = out.result.GetText()
			e.barcodeType = out.result.GetBarcodeFormat().String()
		}
		if e.barcodeOpen {
			e.barcodeOpen = false
			if out.err != nil {
				e.setOCRNotice("No supported barcode found")
			} else {
				e.showBarcodeResult()
			}
		}
		e.composeUI()
		e.flush()
	}
	wake, err := e.newWake(func() {
		select {
		case out := <-done:
			finish(out)
		default:
			e.barcodeBusy = false
		}
	})
	if err != nil {
		e.barcodeBusy = false
		return
	}
	ctx := e.display.Context()
	closed := e.closed
	go func() {
		r, err := decodeBarcode(snapshot)
		done <- outcome{r, err}
		select {
		case <-wake.ready:
			_ = ctx.WriteMsg(wake.request, nil)
		case <-closed:
		}
	}()
}
