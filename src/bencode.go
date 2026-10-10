package main

type bencodeInfo struct {
	Pieces   string
	PieceLen int
	Length   int
	Name     string
}

type bencodeTorrent struct {
	Annouce string
	info    bencodeInfo
}
