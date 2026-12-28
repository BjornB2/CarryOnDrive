// Package vec registers the unmodified stock sqlite-vec extension in SQLite.
package vec

// #cgo CFLAGS: -DSQLITE_CORE
// #cgo linux CFLAGS: -include sys/types.h
// #cgo linux LDFLAGS: -lm
// #include "sqlite-vec.h"
// static int carryon_vec_auto(void) {
//   return sqlite3_auto_extension((void(*)(void))sqlite3_vec_init);
// }
import "C"

func Auto() { C.carryon_vec_auto() }
