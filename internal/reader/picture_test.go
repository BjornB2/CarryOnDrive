package reader

import (
	"os"
	"path/filepath"
	"testing"
)

func TestPictureDrive(t *testing.T) {
	if os.Getenv("COD_VISUAL") != "1" {
		t.Skip()
	}
	root := "/Volumes/CarryOn"
	files, _ := filepath.Glob(root + "/Library/Wikipedia/*.zim")
	s, e := Start(root, files[0])
	if e != nil {
		t.Fatal(e)
	}
	defer s.Close()
	pics := s.Pictures(t.Context(), "Grote_of_Sint-Bavokerk")
	if len(pics) == 0 {
		t.Fatal("no pictures")
	}
	for _, p := range pics {
		t.Log(p.Alt, len(p.Image))
	}
}
