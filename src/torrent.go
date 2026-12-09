package torrent

import (
	"fmt"
	"io"
	"net/url"
	"strconv"
)

type TorrentFile struct {
	Announce    string
	InfoHash    [20]byte
	PieceHashes [][20]byte
	PieceLength int
	Length      int64
	Name        string
}

func ParseTorrent(r io.Reader) (*TorrentFile, error) {
	parsed, err := Open(r)
	if err != nil {
		return nil, err
	}

	length := parsed.Info.Length
	if len(parsed.Info.Files) > 0 {
		length = 0
		for _, file := range parsed.Info.Files {
			if file.Length < 0 || length > int64(^uint64(0)>>1)-file.Length {
				return nil, fmt.Errorf("torrent contains an invalid total file length")
			}
			length += file.Length
		}
	}
	if length < 0 {
		return nil, fmt.Errorf("torrent contains a negative file length")
	}
	if parsed.Info.Name == "" {
		return nil, fmt.Errorf("torrent is missing its name")
	}
	if parsed.Info.PieceLength <= 0 {
		return nil, fmt.Errorf("torrent contains an invalid piece length")
	}

	return &TorrentFile{
		Announce:    parsed.Announce,
		PieceLength: parsed.Info.PieceLength,
		Length:      length,
		Name:        parsed.Info.Name,
	}, nil
}

func (t *TorrentFile) buildTrackerURL(peerID [20]byte, port uint16) (string, error) {
	base, err := url.Parse(t.Announce)
	if err != nil {
		return "", err
	}
	params := url.Values{
		"info_hash":  []string{string(t.InfoHash[:])},
		"peer_id":    []string{string(peerID[:])},
		"port":       []string{strconv.Itoa(int(port))}, //Port
		"uploaded":   []string{"0"},
		"downloaded": []string{"0"},
		"compact":    []string{"1"},
		"left":       []string{strconv.FormatInt(t.Length, 10)},
	}
	base.RawQuery = params.Encode()
	return base.String(), nil
}
