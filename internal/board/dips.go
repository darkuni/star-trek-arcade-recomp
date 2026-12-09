package board

import "github.com/darkuni/star-trek-arcade-recomp/internal/dipui"

// Factory DIP settings (MAME startrek driver): upright, demo sounds on,
// 4 photon torpedoes, easy, bonus at 30000; 1 coin 1 credit on both chutes.
// Bits are active low: a switch that is ON pulls its bit to 0. The banks
// are numbered with bit 0 as switch 8.
const (
	DefaultDSW1 = 0x8d // port D3D2
	DefaultDSW2 = 0x33 // port D1D0
)

var segaCoinage = []dipui.Setting{
	{Value: 0x0, Name: "4 COINS 1 CREDIT"}, {Value: 0x1, Name: "3 COINS 1 CREDIT"},
	{Value: 0x9, Name: "2 COINS 1 CREDIT 5/3 6/4"}, {Value: 0xa, Name: "2 COINS 1 CREDIT 4/3"},
	{Value: 0x2, Name: "2 COINS 1 CREDIT"}, {Value: 0x3, Name: "1 COIN 1 CREDIT"},
	{Value: 0xb, Name: "1 COIN 1 CREDIT 5/6"}, {Value: 0xc, Name: "1 COIN 1 CREDIT 4/5"},
	{Value: 0xd, Name: "1 COIN 1 CREDIT 2/3"}, {Value: 0x4, Name: "1 COIN 2 CREDITS"},
	{Value: 0xf, Name: "1 COIN 2 CREDITS 4/9"}, {Value: 0xe, Name: "1 COIN 2 CREDITS 5/11"},
	{Value: 0x5, Name: "1 COIN 3 CREDITS"}, {Value: 0x6, Name: "1 COIN 4 CREDITS"},
	{Value: 0x7, Name: "1 COIN 5 CREDITS"}, {Value: 0x8, Name: "1 COIN 6 CREDITS"},
}

func shifted(s []dipui.Setting, sh uint) []dipui.Setting {
	out := make([]dipui.Setting, len(s))
	for i, v := range s {
		out[i] = dipui.Setting{Value: v.Value << sh, Name: v.Name, Warn: v.Warn}
	}
	return out
}

// DIPSpec is Star Trek's two switch banks for the DIP screen.
var DIPSpec = &dipui.Spec{
	Title: "STAR TREK DIP SWITCHES",
	Banks: []dipui.Bank{
		{Name: "SW1", Port: "D3D2", Default: DefaultDSW1, Switch: dipui.Reversed},
		{Name: "SW2", Port: "D1D0", Default: DefaultDSW2, Switch: dipui.Reversed},
	},
	Fields: []dipui.Field{
		{Bank: 0, Mask: 0x01, Name: "CABINET", Settings: []dipui.Setting{{Value: 0x01, Name: "UPRIGHT"}, {Value: 0x00, Name: "COCKTAIL"}}},
		{Bank: 0, Mask: 0x02, Name: "DEMO SOUNDS", Settings: []dipui.Setting{{Value: 0x02, Name: "OFF"}, {Value: 0x00, Name: "ON"}}},
		{Bank: 0, Mask: 0x0c, Name: "PHOTON TORPEDOES", Settings: []dipui.Setting{{Value: 0x00, Name: "1"}, {Value: 0x04, Name: "2"}, {Value: 0x08, Name: "3"}, {Value: 0x0c, Name: "4"}}},
		{Bank: 0, Mask: 0x30, Name: "DIFFICULTY", Settings: []dipui.Setting{{Value: 0x00, Name: "EASY"}, {Value: 0x10, Name: "MEDIUM"}, {Value: 0x20, Name: "HARD"}, {Value: 0x30, Name: "TOURNAMENT"}}},
		{Bank: 0, Mask: 0xc0, Name: "BONUS LIFE", Settings: []dipui.Setting{{Value: 0x00, Name: "10000"}, {Value: 0x40, Name: "20000"}, {Value: 0x80, Name: "30000"}, {Value: 0xc0, Name: "40000"}}},
		{Bank: 1, Mask: 0x0f, Name: "COIN A", Settings: segaCoinage},
		{Bank: 1, Mask: 0xf0, Name: "COIN B", Settings: shifted(segaCoinage, 4)},
	},
	Notes: []string{
		"SETTINGS FROM MAME'S SEGAG80V DRIVER. SAVED WITH YOUR SETTINGS.",
	},
}

// DIPScreen makes the DIP screen for this board's switches.
func (b *Board) DIPScreen() *dipui.Screen {
	banks := []*byte{&b.DSW1, &b.DSW2}
	s := dipui.New(DIPSpec, func(i int) byte { return *banks[i] }, func(i int, v byte) { *banks[i] = v })
	s.OnReset = b.Reset
	return s
}
