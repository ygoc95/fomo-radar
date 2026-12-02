.PHONY: fmt vet test build run fixture serve clean

fmt:
	gofmt -s -w .

vet:
	go vet ./...

test:
	go test -count=1 ./...

build:
	go build -o ./bin/fomoradar ./cmd/fomoradar

run:
	go run ./cmd/fomoradar run --out ./dist

fixture:
	go run ./cmd/fomoradar run --fixture ./testdata/fixtures_signals.json --db ./tmp-fixture.db --snapshots ./tmp-snaps --out ./tmp-dist --goatcounter off

serve:
	go run ./cmd/fomoradar serve --dir ./dist --addr :8080

clean:
	rm -rf ./dist ./bin ./tmp-* ./coverage.out ./fomo-radar.db*
