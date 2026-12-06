package domain

import (
	"errors"
	"testing"
)

func TestCheckTelegramPhotoDimensions(t *testing.T) {
	cases := []struct {
		name          string
		w, h          int
		wantErr       error
		wantNoErrBody bool
	}{
		{name: "landscape typical", w: 1200, h: 800},
		{name: "exactly at sum limit", w: 9000, h: 1000},
		{name: "exactly at ratio limit", w: 2000, h: 100},
		{name: "unknown dimensions pass", w: 0, h: 0},
		{name: "sum too large", w: 9000, h: 2000, wantErr: ErrPhotoTooLarge},
		{name: "ratio too large", w: 4000, h: 100, wantErr: ErrPhotoAspectBad},
		{name: "ratio too large portrait", w: 100, h: 4000, wantErr: ErrPhotoAspectBad},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			err := CheckTelegramPhotoDimensions(c.w, c.h)
			if c.wantErr == nil {
				if err != nil {
					t.Fatalf("CheckTelegramPhotoDimensions(%d,%d) = %v, want nil", c.w, c.h, err)
				}
				return
			}
			if !errors.Is(err, c.wantErr) {
				t.Fatalf("CheckTelegramPhotoDimensions(%d,%d) = %v, want %v", c.w, c.h, err, c.wantErr)
			}
		})
	}
}
