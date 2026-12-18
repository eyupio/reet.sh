package scan

import (
	"context"
	"fmt"
	"io"

	"github.com/eyupio/reet.sh/internal/store"
)

// processOwnCopyReads reads each copy the controller asked to compare, within
// the 2 MB cap, and uploads the files or a plain refusal to the controller.
func processOwnCopyReads(ctx context.Context, c agentConfig, home string, reqs []store.OwnCopyReadRequest, version string, out io.Writer) []error {
	var errs []error
	for _, req := range reqs {
		res := store.OwnCopyReadResult{Folder: req.Folder, Name: req.Name}
		files, digest, err := readOwnCopy(home, req.Folder, req.Name)
		if err != nil {
			res.Error = err.Error()
			fmt.Fprintf(out, "Skills: could not read the copy of %s in %s: %v\n", req.Name, req.Folder, err)
		} else {
			res.Files = files
			res.Digest = digest
		}
		if err := agentRequestContext(ctx, c, "/api/v2/sync/skills/own-copy-files", res, nil, version); err != nil {
			errs = append(errs, fmt.Errorf("could not send the copy of %s in %s to compare: %w", req.Name, req.Folder, err))
		}
	}
	return errs
}
