package qdrant

import (
	"context"
	"fmt"
	"hash/fnv"

	"github.com/qdrant/go-client/qdrant"
	"local-rag-mcp/internal/storage"
)

type QdrantEngine struct {
	client *qdrant.Client
	host   string
	port   int
	dbName string
	dims   int
}

func NewQdrantEngine(host string, port int, dbName string, dims int) (*QdrantEngine, error) {
	client, err := qdrant.NewClient(&qdrant.Config{
		Host: host,
		Port: port,
	})
	if err != nil {
		return nil, err
	}
	return &QdrantEngine{
		client: client,
		host:   host,
		port:   port,
		dbName: dbName,
		dims:   dims,
	}, nil
}

func (q *QdrantEngine) EnsureCollection(ctx context.Context) error {
	exists, err := q.client.CollectionExists(ctx, q.dbName)
	if err != nil {
		return err
	}
	if exists {
		return nil
	}

	err = q.client.CreateCollection(ctx, &qdrant.CreateCollection{
		CollectionName: q.dbName,
		VectorsConfig: qdrant.NewVectorsConfig(&qdrant.VectorParams{
			Size:     uint64(q.dims),
			Distance: qdrant.Distance_Cosine,
		}),
	})
	return err
}

func (q *QdrantEngine) DeleteCollection(ctx context.Context) error {
	return q.client.DeleteCollection(ctx, &qdrant.DeleteCollection{
		CollectionName: q.dbName,
	})
}

func (q *QdrantEngine) Search(ctx context.Context, vector []float32, limit int) ([]storage.SearchResult, error) {
	limit64 := uint64(limit)
	res, err := q.client.Query(ctx, &qdrant.QueryPoints{
		CollectionName: q.dbName,
		Query:          qdrant.NewQuery(vector...),
		Limit:          &limit64,
		WithPayload:    qdrant.NewWithPayload(true),
	})
	if err != nil {
		return nil, err
	}

	var results []storage.SearchResult
	for _, p := range res {
		filepath := ""
		chunkID := 0
		snippet := ""

		if p.Payload != nil {
			if val, ok := p.Payload["filepath"]; ok {
				filepath = val.GetStringValue()
			}
			if val, ok := p.Payload["chunk_id"]; ok {
				chunkID = int(val.GetIntegerValue())
			}
			if val, ok := p.Payload["snippet"]; ok {
				snippet = val.GetStringValue()
			}
		}

		results = append(results, storage.SearchResult{
			Filepath: filepath,
			ChunkID:  chunkID,
			Snippet:  snippet,
			Score:    p.Score,
		})
	}

	return results, nil
}

func (q *QdrantEngine) GetChunk(ctx context.Context, filepath string, chunkID int) (string, error) {
	id := generateID(filepath, chunkID)
	res, err := q.client.Get(ctx, &qdrant.GetPoints{
		CollectionName: q.dbName,
		Ids:            []*qdrant.PointId{qdrant.NewIDNum(id)},
		WithPayload:    qdrant.NewWithPayload(true),
	})
	if err != nil {
		return "", err
	}
	if len(res) == 0 {
		return "", storage.ErrChunkNotFound
	}

	p := res[0]
	if p.Payload != nil {
		if val, ok := p.Payload["content"]; ok {
			return val.GetStringValue(), nil
		}
	}

	return "", storage.ErrChunkNotFound
}

func (q *QdrantEngine) Insert(ctx context.Context, records []storage.ChunkRecord) error {
	var points []*qdrant.PointStruct
	for _, r := range records {
		id := generateID(r.Filepath, r.ChunkID)

		snippet := r.Content
		if len(snippet) > 200 {
			snippet = snippet[:200]
		}

		point := &qdrant.PointStruct{
			Id:      qdrant.NewIDNum(id),
			Vectors: qdrant.NewVectorsDense(r.Vector),
			Payload: map[string]*qdrant.Value{
				"filepath": qdrant.NewValueString(r.Filepath),
				"chunk_id": qdrant.NewValueInt(int64(r.ChunkID)),
				"snippet":  qdrant.NewValueString(snippet),
				"content":  qdrant.NewValueString(r.Content),
			},
		}
		points = append(points, point)
	}

	_, err := q.client.Upsert(ctx, &qdrant.UpsertPoints{
		CollectionName: q.dbName,
		Points:         points,
	})
	return err
}

func (q *QdrantEngine) DeleteFile(ctx context.Context, filepath string) error {
	filter := &qdrant.Filter{
		Must: []*qdrant.Condition{
			qdrant.NewMatchKeyword("filepath", filepath),
		},
	}
	_, err := q.client.Delete(ctx, &qdrant.DeletePoints{
		CollectionName: q.dbName,
		Points:         qdrant.NewPointsSelectorFilter(filter),
	})
	return err
}

func (q *QdrantEngine) Close() error {
	return q.client.Close()
}

func generateID(filepath string, chunkID int) uint64 {
	h := fnv.New64a()
	h.Write([]byte(fmt.Sprintf("%s:%d", filepath, chunkID)))
	return h.Sum64()
}
