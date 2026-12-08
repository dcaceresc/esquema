package result

import (
	"context"
	"errors"
	"fmt"
	"math/rand"
	"slices"
	"testing"
)

func TestOrderRetainsStableTiesAcrossExternalRuns(t *testing.T) {
	store, err := New([]string{"key"})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(store.Close)
	var nulls, empties, blues, reds []int
	for i := range 10 {
		for _, v := range []Cell{{Text: "red"}, {Null: true}, {Text: "blue"}, {Text: ""}} {
			if err := store.Append([]Cell{v}); err != nil {
				t.Fatal(err)
			}
		}
		reds = append(reds, i*4)
		nulls = append(nulls, i*4+1)
		blues = append(blues, i*4+2)
		empties = append(empties, i*4+3)
	}
	for _, budget := range []int{1, orderKeyBudget} {
		for _, descending := range []bool{false, true} {
			got, err := store.orderContext(context.Background(), 0, descending, budget)
			want := slices.Concat(nulls, empties, blues, reds)
			if descending {
				want = slices.Concat(reds, blues, empties, nulls)
			}
			if err != nil || !slices.Equal(got, want) {
				t.Fatalf("budget=%d descending=%v, ids=%v, want %v, error=%v", budget, descending, got, want, err)
			}
		}
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := store.OrderContext(ctx, 0, false); !errors.Is(err, context.Canceled) {
		t.Fatalf("canceled order: %v", err)
	}
}

func BenchmarkStoreOrder(b *testing.B) {
	for _, count := range []int{2048, 100_000} {
		b.Run(fmt.Sprint(count), func(b *testing.B) {
			store, err := New([]string{"key", "first", "second", "third", "fourth", "fifth"})
			if err != nil {
				b.Fatal(err)
			}
			defer store.Close()
			rng := rand.New(rand.NewSource(42))
			row := []Cell{{}, {Text: "alpha"}, {Text: "lorem ipsum dolor sit amet"}, {Text: "123.45"}, {Null: true}, {Text: "2026-12-06T14:00:00Z"}}
			for i := 1; i <= count; i++ {
				row[0].Text = fmt.Sprintf("%08d", rng.Intn(100_000_000))
				if err := store.Append(row); err != nil {
					b.Fatal(err)
				}
				if i%256 == 0 || i == count {
					if err := store.Flush(); err != nil {
						b.Fatal(err)
					}
				}
			}
			b.ReportAllocs()
			for b.Loop() {
				if _, err := store.OrderContext(context.Background(), 0, false); err != nil {
					b.Fatal(err)
				}
			}
		})
	}
}
