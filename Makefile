TARGET ?= blast-radius
REPO ?= ../$(TARGET)
SUPAVERSE ?= ../supaverse
COMMIT ?= HEAD
PERSONA ?= personas/sre-lead-4h.yaml
COMPANY ?= companies/toy-gateway
BACKEND ?= local
RUN ?= runs/$(shell date -u +%Y-%m-%d)-$(notdir $(COMPANY))-$(basename $(notdir $(PERSONA)))-01

.PHONY: test build stage run preflight check score record

test:
	test -z "$$(gofmt -l .)"
	go vet ./...
	go test ./...
	python3 -m unittest discover -s targets/surfactor -p 'test_*.py'
	python3 -m unittest discover -s targets/surfactor-board -p 'test_*.py'
	python3 -m unittest discover -s targets/code-pantry -p 'test_*.py'
	python3 -m unittest discover -s targets/code-pantry-place -p 'test_*.py'
	python3 -m unittest discover -s targets/jat-util -p 'test_*.py'
	python3 -m unittest discover -s targets/jat-util-release -p 'test_*.py'
	python3 -m unittest discover -s targets/ubervent-itapp -p 'test_*.py'
	python3 -m unittest discover -s targets/ubervent-itapp-wants -p 'test_*.py'
	python3 -m unittest discover -s targets/ubervent-pantry -p 'test_*.py'
	python3 -m unittest discover -s targets/ubervent-scanner -p 'test_*.py'
	python3 -m unittest discover -s targets/ubervent-stocktake -p 'test_*.py'
	python3 -m unittest discover -s targets/bas-by-hand -p 'test_*.py'
	python3 -m unittest discover -s skills/pressure-treat-idea -p 'test_*.py'

build:
	go build -o pt ./cmd/pt

stage: build
	./pt stage --persona $(PERSONA) --company $(COMPANY) --target $(TARGET) $(if $(BASELINE),,--repo $(REPO) --commit $(COMMIT)) --supaverse $(SUPAVERSE) --run $(RUN) --backend $(BACKEND) $(if $(ALSO),--also $(ALSO))

run: build
	./pt run --run $(RUN) --backend $(BACKEND)

preflight: build
	./pt run --run $(RUN) --backend vm --preflight

check: build
	./pt check --run $(RUN) --supaverse $(SUPAVERSE)

score: build
	./pt score --run $(RUN) --supaverse $(SUPAVERSE)

record: build
	./pt record --run $(RUN) --supaverse $(SUPAVERSE)
