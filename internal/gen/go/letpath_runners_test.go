package gogen_test

// The programs that read a let-path fixture's generated Go and print what the evaluator's answers package prints, line for line (letpath_test.go).
const (
	letPathBakedRunner = `package main

import (
	"fmt"

	"example.com/gen/demo"
)

func main() {
	c2, c3, t2 := demo.GetC2IDs(), demo.GetC3IDs(), demo.GetT2IDs()
	fmt.Printf("c1 %s\n", demo.GetC1ID())
	fmt.Printf("c2 %d %s %s\n", c2.Len(), c2.At(0), c2.At(1))
	fmt.Printf("c3 %d %s %s\n", c3.Len(), c3.At(0), c3.At(1))
	fmt.Printf("n1 %d\n", demo.GetN1ID())
	fmt.Printf("t1 %s\n", demo.GetT1ID())
	fmt.Printf("t2 %d %s %s\n", t2.Len(), t2.At(0), t2.At(1))
	fmt.Printf("p1 %s\n", demo.GetP1ID())
	fmt.Printf("pick %s\n", demo.Pick())
	rows, krows := demo.GetRows(), demo.GetKrows()
	r1, _ := rows.Find("r1")
	r2, _ := rows.Find("r2")
	o1, _ := r1.OID()
	u1, _ := r1.UID()
	_, ok2 := r2.OID()
	_, uk2 := r2.UID()
	fmt.Printf("r1 %s %s %d %s %d %s %s %s %d\n", r1.SID(), o1, r1.LIDs().Len(), r1.LIDs().At(0), r1.NID(), r1.TID(), u1, r1.PID(), r1.M().Len())
	fmt.Printf("r2 %s %t %d %d %s %t %s %d\n", r2.SID(), !ok2, r2.LIDs().Len(), r2.NID(), r2.TID(), !uk2, r2.PID(), r2.M().Len())
	k1, k2 := krows.At(0), krows.At(1)
	_, kok1 := k1.OID()
	ko2, _ := k2.OID()
	fmt.Printf("k1 %s %t %s\n", k1.SID(), !kok1, k1.TID())
	fmt.Printf("k2 %s %s %s\n", k2.SID(), ko2, k2.TID())
}
`
	letPathDataRunner = `package main

import (
	"fmt"
	"os"

	"example.com/gen/dat"
)

func main() {
	dir := os.Args[1]
	rows, err := dat.LoadRows(dir + "/rows.json")
	if err != nil {
		fmt.Println(err)
		os.Exit(1)
	}
	krows, err := dat.LoadKrows(dir + "/krows.json")
	if err != nil {
		fmt.Println(err)
		os.Exit(1)
	}
	r1, _ := rows.Find("r1")
	r2, _ := rows.Find("r2")
	o1, _ := r1.OID()
	u1, _ := r1.UID()
	_, ok2 := r2.OID()
	_, uk2 := r2.UID()
	fmt.Printf("r1 %s %s %d %s %d %s %s %s %d\n", r1.SID(), o1, r1.LIDs().Len(), r1.LIDs().At(0), r1.NID(), r1.TID(), u1, r1.PID(), r1.M().Len())
	fmt.Printf("r2 %s %t %d %d %s %t %s %d\n", r2.SID(), !ok2, r2.LIDs().Len(), r2.NID(), r2.TID(), !uk2, r2.PID(), r2.M().Len())
	k1, k2 := krows.At(0), krows.At(1)
	_, kok1 := k1.OID()
	ko2, _ := k2.OID()
	fmt.Printf("k1 %s %t %s\n", k1.SID(), !kok1, k1.TID())
	fmt.Printf("k2 %s %s %s\n", k2.SID(), ko2, k2.TID())
}
`
	letPathTypesRunner = `package main

import (
	"fmt"
	"os"

	"example.com/gen/typ"
)

func main() {
	r, err := typ.DecodeRow([]byte(os.Args[1]))
	if err != nil {
		fmt.Println(err)
		os.Exit(1)
	}
	o, _ := r.OID()
	u, _ := r.UID()
	fmt.Printf("row %s %s %d %s %d %s %s %d\n", r.SID(), o, r.LIDs().Len(), r.LIDs().At(0), r.NID(), r.TID(), u, r.M().Len())
}
`
)
