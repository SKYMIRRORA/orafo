package assets

import (
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"sync"

	"orafo/internal/data"
	"orafo/internal/domain"
	"orafo/internal/objectstore"
)

type uploadPublicationKey struct{}

// RegisterLocalOperationInBranchWithProvenance admits deterministic local
// output through the existing workspace quota -> project -> CAS publication
// transaction. It preserves the original operation and server-issued proof.
func (s *Service) RegisterLocalOperationInBranchWithProvenance(ctx context.Context, p data.Principal, projectID, branchID, entityID, operationID, name, mime string, reader io.Reader, provenance domain.Row) (domain.Asset, domain.Take, error) {
	ctx = context.WithValue(ctx, uploadPublicationKey{}, true)
	return s.RegisterOperationInBranchWithProvenance(ctx, p, projectID, branchID, entityID, operationID, name, mime, reader, provenance)
}

// Unreserved browser uploads and deterministic local text output opt into
// quota-gated publication. The local recipe is selected at registration.
// Provider and resumable registration retain their original admission contracts.
func (s *Service) RegisterUploadOperationInBranch(ctx context.Context, p data.Principal, projectID, branchID, entityID, operationID, name, mime string, reader io.Reader) (domain.Asset, domain.Take, error) {
	ctx = context.WithValue(ctx, uploadPublicationKey{}, true)
	return s.RegisterOperationInBranch(ctx, p, projectID, branchID, entityID, operationID, name, mime, reader)
}

func (s *Service) RegisterUploadAuxiliaryInBranch(ctx context.Context, p data.Principal, projectID, branchID, sourceAssetID, operationID, name string, reader io.Reader) (domain.Asset, error) {
	ctx = context.WithValue(ctx, uploadPublicationKey{}, true)
	return s.RegisterAuxiliaryInBranch(ctx, p, projectID, branchID, sourceAssetID, operationID, name, reader)
}

func quotaPublication(ctx context.Context) bool {
	enabled, _ := ctx.Value(uploadPublicationKey{}).(bool)
	return enabled
}

func (s *Service) publishVerifiedUpload(ctx context.Context, p data.Principal, temp, key, sum string, n int64, mime, name string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	dest, err := s.Path(key)
	if err != nil {
		return err
	}
	// Acquire the CAS mutex inside the publication hook: quota -> project -> CAS,
	// matching archive publication rather than holding CAS while waiting for SQL.
	cacheLock, _ := s.cacheLocks.LoadOrStore(key, &sync.Mutex{})
	mu := cacheLock.(*sync.Mutex)
	if err = lockCacheContext(ctx, mu); err != nil {
		return err
	}
	defer mu.Unlock()
	if err = os.MkdirAll(filepath.Dir(dest), 0700); err != nil {
		return err
	}
	existing, existingSize, existingErr := objectstore.HashFileContext(ctx, dest)
	if existingErr == nil && (existing != sum || existingSize != n) {
		if err = os.Rename(dest, dest+".corrupt-"+domain.ID()); err != nil {
			return err
		}
		existingErr = os.ErrNotExist
	}
	if errors.Is(existingErr, os.ErrNotExist) {
		stagedHash, stagedSize, verifyErr := objectstore.HashFileContext(ctx, temp)
		if verifyErr != nil {
			return verifyErr
		}
		if stagedHash != sum || stagedSize != n {
			return domain.E("checksum_mismatch", "上传临时原件在发布前发生变化")
		}
		if err = os.Rename(temp, dest); err != nil {
			if hash, size, check := objectstore.HashFileContext(ctx, dest); check != nil || hash != sum || size != n {
				if ctx.Err() != nil {
					return ctx.Err()
				}
				return err
			}
		}
	} else if existingErr != nil {
		return existingErr
	}
	remote, err := s.remote()
	if err != nil {
		return err
	}
	if remote != nil {
		return remote.PutFile(ctx, objectstore.Key(p.WorkspaceID, key), dest, mime, name, sum)
	}
	return nil
}
