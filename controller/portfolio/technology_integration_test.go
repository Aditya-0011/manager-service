//go:build integration

package portfolio

import (
	"context"
	"errors"
	"os"
	"testing"

	"manager/internal/faults"

	"github.com/Aditya-0011/common/contracts/go/manager"
	"github.com/jackc/pgx/v5/pgxpool"
)

func setupTechnology(t *testing.T) *pgxpool.Pool {
	t.Helper()
	url := os.Getenv("MANAGER_TEST_POSTGRES_URL")
	if url == "" {
		t.Skip("MANAGER_TEST_POSTGRES_URL is not set")
	}
	ctx := context.Background()
	pool, err := pgxpool.New(ctx, url)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)

	if _, err := pool.Exec(ctx, `drop schema if exists portfolio cascade`); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"master", "technology", "technology"} {
		script, err := os.ReadFile("../../sql/" + name + ".sql")
		if err != nil {
			t.Fatal(err)
		}
		if _, err := pool.Exec(ctx, string(script)); err != nil {
			t.Fatalf("loading %s.sql: %v", name, err)
		}
	}
	return pool
}

func listTechnologies(t *testing.T, server manager.PortfolioServiceServer, userID int32) []*manager.Technology {
	t.Helper()
	res, err := server.GetTechnologies(context.Background(), &manager.SimpleRequest{UserId: userID})
	if err != nil {
		t.Fatal(err)
	}
	return res.GetTechnologies()
}

func TestTechnologyCategoryAndVisibility(t *testing.T) {
	pool := setupTechnology(t)
	server := NewServer(pool)
	ctx := context.Background()

	_, err := server.CreateTechnology(ctx, &manager.TechnologyCreateRequest{
		UserId:           1,
		Name:             "gRPC",
		ImageUrl:         "https://example.com/grpc.svg",
		FallbackImageUrl: "https://example.com/grpc.png",
		Category:         manager.TechnologyCategory_TECHNOLOGY_CATEGORY_APIS,
		Visibility:       manager.TechnologyVisibility_TECHNOLOGY_VISIBILITY_ACADEMIC,
	})
	if err != nil {
		t.Fatal(err)
	}

	techs := listTechnologies(t, server, 1)
	if len(techs) != 1 {
		t.Fatalf("got %d technologies, want 1", len(techs))
	}
	tech := techs[0]
	if tech.GetCategory() != manager.TechnologyCategory_TECHNOLOGY_CATEGORY_APIS || tech.GetVisibility() != manager.TechnologyVisibility_TECHNOLOGY_VISIBILITY_ACADEMIC {
		t.Fatalf("created %v/%v", tech.GetCategory(), tech.GetVisibility())
	}

	update := &manager.TechnologyUpdateRequest{
		UserId:           1,
		Id:               tech.GetId(),
		Name:             "gRPC",
		ImageUrl:         "https://example.com/grpc.svg",
		FallbackImageUrl: "https://example.com/grpc.png",
		Category:         manager.TechnologyCategory_TECHNOLOGY_CATEGORY_OTHER,
		Visibility:       manager.TechnologyVisibility_TECHNOLOGY_VISIBILITY_HIDDEN,
	}
	if _, err := server.UpdateTechnology(ctx, update); err != nil {
		t.Fatal(err)
	}
	tech = listTechnologies(t, server, 1)[0]
	if tech.GetCategory() != manager.TechnologyCategory_TECHNOLOGY_CATEGORY_OTHER || tech.GetVisibility() != manager.TechnologyVisibility_TECHNOLOGY_VISIBILITY_HIDDEN {
		t.Fatalf("updated %v/%v", tech.GetCategory(), tech.GetVisibility())
	}

	update.UserId = 2
	if _, err := server.UpdateTechnology(ctx, update); !errors.Is(err, faults.ErrTechnologyNotFound) {
		t.Fatalf("other user's update: %v", err)
	}
	if got := listTechnologies(t, server, 2); len(got) != 0 {
		t.Fatalf("user 2 sees %d technologies", len(got))
	}

	for _, tc := range []struct {
		name       string
		category   int
		visibility int
	}{
		{"legacy academics", 6, 1},
		{"legacy none", 7, 1},
		{"unspecified category", 0, 1},
		{"unknown category", 11, 1},
		{"unspecified visibility", 1, 0},
		{"unknown visibility", 1, 4},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var code int16
			err := pool.QueryRow(ctx,
				`select outcode from portfolio.edit_technology($1, $2, $3, $4, $5, $6, $7)`,
				-1, 1, "Bad", "https://example.com/a.svg", "https://example.com/a.png", tc.category, tc.visibility,
			).Scan(&code)
			if err != nil {
				t.Fatal(err)
			}
			if code != 2 {
				t.Fatalf("outcode %d, want 2", code)
			}
		})
	}

	if _, err := pool.Exec(ctx,
		`insert into portfolio.technology (userId, name, imageUrl, fallbackImageUrl, category) values (3, 'Go', 'https://example.com/go.svg', 'https://example.com/go.png', 4)`,
	); err != nil {
		t.Fatal(err)
	}
	if got := listTechnologies(t, server, 3); len(got) != 1 || got[0].GetVisibility() != manager.TechnologyVisibility_TECHNOLOGY_VISIBILITY_SHOWN {
		t.Fatalf("default visibility: %v", got)
	}

	var constraints int
	if err := pool.QueryRow(ctx,
		`select count(*) from pg_constraint where conrelid = 'portfolio.technology'::regclass and conname in ('technology_category_check', 'technology_visibility_check')`,
	).Scan(&constraints); err != nil {
		t.Fatal(err)
	}
	if constraints != 2 {
		t.Fatalf("got %d check constraints, want 2", constraints)
	}

	if _, err := server.DeleteTechnology(ctx, &manager.DeleteRequest{UserId: 1, Id: tech.GetId()}); err != nil {
		t.Fatal(err)
	}
}
