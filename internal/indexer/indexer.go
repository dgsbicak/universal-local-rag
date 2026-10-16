// Package indexer handles document indexing.
package indexer

import "context"

type Indexer interface {
	IndexFile(ctx context.Context, filepath string) error
}
