.PHONY: dev down build musician run

VERSION ?= dev
DATE := $(shell date -u +%Y-%m-%dT%H:%M:%SZ)

LDFLAGS = -X main.buildVersion=$(VERSION) \
	-X main.buildDate=$(DATE)

S3_ENDPOINT := http://localhost:9000
S3_REGION := us-east-1
S3_BUCKET := musician
S3_ACCESS_KEY := musician
S3_SECRET_KEY := musician-local-secret

dev:
	docker compose up -d --wait rustfs
	docker compose run --rm --no-deps rustfs-init
	go run ./cmd/musician \
		-s3e $(S3_ENDPOINT) \
		-s3r $(S3_REGION) \
		-s3b $(S3_BUCKET) \
		-s3ak $(S3_ACCESS_KEY) \
		-s3sk $(S3_SECRET_KEY)

down:
	docker compose down

musician:
	go build -buildvcs=false -ldflags "$(LDFLAGS)" -o musician ./cmd/musician

build: musician

run: ./musician \
		-a= \
		-domain= \
		-d= \
		-s3e= \
		-s3r= \
		-s3b= \
		-s3ak= \
		-s3sk= \
		-k= \
		-s=false \
		-p=
