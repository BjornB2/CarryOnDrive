package library

import "testing"

func TestCornerFrame(t *testing.T) {
	c, ok := cadInside(`{"bodies":[{"name":"plate","bbox":{"min":[0,0,0],"max":[60,40,30]},"planes":[{"area":400,"centroid":[30,2,16],"plane_normal":[0,1,0]},{"area":350,"centroid":[30,21,2],"plane_normal":[0,0,1]}]}]}`)
	if !ok || c.Width != 38 || c.Height != 28 || c.Origin != (cadVec{30, 2, 2}) {
		t.Fatal(c)
	}
	if _, err := c.compile(`{"points":[[0,0],[12,0],[9,9],[0,9]],"thickness":2}`); err != nil {
		t.Fatal(err)
	}
	if _, err := c.compile(`{"points":[[0,0],[12,0],[9,9],[0,39]],"thickness":2}`); err == nil {
		t.Fatal("outside")
	}
}
