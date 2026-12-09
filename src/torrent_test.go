package torrent

import (
	"strings"
	"testing"
)

func TestParseTorrentSingleFile(t *testing.T) {
	raw := "d4:infod6:lengthi7e4:name4:spam12:piece lengthi4e6:pieces0:ee"

	parsed, err := ParseTorrent(strings.NewReader(raw))
	if err != nil {
		t.Fatalf("ParseTorrent returned an error: %v", err)
	}
	if parsed.Name != "spam" || parsed.Length != 7 || parsed.PieceLength != 4 {
		t.Fatalf("unexpected parsed torrent: %+v", parsed)
	}
}

func TestParseTorrentMultiFileTotalsPayloadSize(t *testing.T) {
	raw := "d4:infod5:filesld6:lengthi3e4:pathl3:oneeed6:lengthi5e4:pathl3:twoeee4:name4:root12:piece lengthi4e6:pieces0:ee"

	parsed, err := ParseTorrent(strings.NewReader(raw))
	if err != nil {
		t.Fatalf("ParseTorrent returned an error: %v", err)
	}
	if parsed.Name != "root" || parsed.Length != 8 {
		t.Fatalf("unexpected multi-file torrent metadata: %+v", parsed)
	}
}

func TestParseTorrentRejectsMissingName(t *testing.T) {
	raw := "d4:infod6:lengthi7e12:piece lengthi4e6:pieces0:ee"

	if _, err := ParseTorrent(strings.NewReader(raw)); err == nil {
		t.Fatal("expected an error for a torrent without a name")
	}
}
