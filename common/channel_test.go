package common

// import (
// 	"fmt"
// 	"math/rand/v2"
// 	"testing"
// 	"time"
// )

// func TestChannel(t *testing.T) {

// 	var ach chan string = make(chan string, 1)
// 	var bch chan string = make(chan string, 1)
// 	var cch chan string = make(chan string, 1)

// 	go func() {
// 		i := 0
// 		for {
// 			ach <- fmt.Sprintf("a %d", i)
// 			i++
// 			time.Sleep(1 * time.Second)
// 		}
// 	}()
// 	go func() {
// 		i := 0
// 		for {
// 			bch <- fmt.Sprintf("b %d", i)
// 			i++
// 			time.Sleep(1 * time.Second)
// 		}
// 	}()
// 	go func() {
// 		i := 0
// 		for {
// 			cch <- fmt.Sprintf("c %d", i)
// 			i++
// 			time.Sleep(1 * time.Second)
// 		}
// 	}()

// 	processFuc := func() {
// 		t := time.Duration(100 + rand.Int64N(800))
// 		time.Sleep(t * time.Millisecond)
// 	}
// 	for {
// 		select {
// 		case dataA := <-ach:
// 			t.Logf("ach data in case a ==== %v", dataA)
// 			processFuc()
// 		case dataB := <-bch:
// 		priorityA1:
// 			for {
// 				select {
// 				case dataA := <-ach:
// 					t.Logf("ach data in case b ==== %v", dataA)
// 					processFuc()
// 				default:
// 					break priorityA1
// 				}
// 			}
// 			t.Logf("bch data in case b ==== %v", dataB)
// 			processFuc()
// 		case dataC := <-cch:
// 		priorityB2:
// 			for {
// 			priorityA2:
// 				for {
// 					select {
// 					case dataA := <-ach:
// 						t.Logf("ach data in case c ==== %v", dataA)
// 						processFuc()
// 					default:
// 						break priorityA2
// 					}
// 				}
// 				select {
// 				case dataB := <-bch:
// 					t.Logf("bch data in case c ==== %v", dataB)
// 					processFuc()
// 				default:
// 					break priorityB2
// 				}
// 			}
// 			t.Logf("cch data in case c ==== %v", dataC)
// 			processFuc()
// 		}
// 	}
// }
