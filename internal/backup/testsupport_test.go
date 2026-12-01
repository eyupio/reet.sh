package backup

import (
	"context"
	"encoding/binary"
)

// HeaderLength is the number of header bytes at the front of data, or 0 when
// there is not yet a whole header.
func HeaderLength(data []byte) int {
	if len(data) < len(ObjectMagic)+4 {
		return 0
	}
	if string(data[:len(ObjectMagic)]) != ObjectMagic {
		return 0
	}
	n := binary.BigEndian.Uint32(data[len(ObjectMagic):])
	if n == 0 || n > MaxManifestBytes {
		return 0
	}
	total := headerFixed + int(n)
	if total > len(data) {
		return 0
	}
	return total
}

// Download opens one copy, from disk or from a destination that still has
// it. A copy protected with a password uses the one stored for its owner.
func (s *Service) Download(ctx context.Context, ownerID int64, id string) (Manifest, []byte, error) {
	return s.download(ctx, ownerID, id, "")
}

// RestoreUser puts one person's shelf back. It never touches another person's.
func (s *Service) RestoreUser(ctx context.Context, userID int64, id string) (int, error) {
	return s.RestoreUserWithPassword(ctx, userID, id, "")
}
