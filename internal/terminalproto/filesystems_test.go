package terminalproto

import "testing"

func TestHealthFilesystemReadingsAreOptionalBoundedAndUnique(t *testing.T) {
	report := testHealth()
	if err := report.Validate(); err != nil {
		t.Fatal(err)
	}
	fs := FilesystemReading{ID: testID, Projects: true, Path: "/srv/project", Bytes: report.Disk}
	report.Filesystems = []FilesystemReading{fs}
	if err := report.Validate(); err != nil {
		t.Fatal(err)
	}
	report.Filesystems = append(report.Filesystems, fs)
	if err := report.Validate(); err == nil {
		t.Fatal("duplicate filesystem accepted")
	}
	report.Filesystems = []FilesystemReading{fs}
	report.Filesystems[0].Path = "/srv/bad\npath"
	if err := report.Validate(); err == nil {
		t.Fatal("invalid path accepted")
	}
	reply := HandshakeReply{ProtocolVersion: Version, RequestID: testID, Generation: 1, FilesystemTargets: []FilesystemTarget{{Path: "/srv/project", Kind: "projects"}}}
	body, err := EncodeHandshakeReply(reply)
	if err != nil {
		t.Fatal(err)
	}
	got, err := DecodeHandshakeReply(body)
	if err != nil || len(got.FilesystemTargets) != 1 || got.FilesystemTargets[0] != reply.FilesystemTargets[0] {
		t.Fatalf("got %+v, %v", got, err)
	}
}
