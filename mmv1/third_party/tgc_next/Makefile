build_dir=bin
TF_CONFIG_FILE=tf-dev-override.tfrc
TEST?=$$(go list -e -f '{{if or .TestGoFiles .XTestGoFiles .Error}}{{.ImportPath}}{{end}}' ./... | grep -v -e '^$$' -e 'github.com/GoogleCloudPlatform/terraform-google-conversion/v7/test/services')

build:
	GO111MODULE=on go build -o ./${build_dir}/tfplan2cai ./cmd/tfplan2cai
	GO111MODULE=on go build -o ./${build_dir}/tgc ./cmd/tgc

test:
	@out=$$(./config-tf-dev-override.sh 2>&1) || { printf '%s\n' "$$out" >&2; exit 1; }
	GO111MODULE=on go build ./...
	TF_CLI_CONFIG_FILE="$${PWD}/${TF_CONFIG_FILE}" GO111MODULE=on go test $(TEST) $(TESTARGS) -timeout 30m -short

test-local: mod-clean test

test-integration:
	@out=$$(./config-tf-dev-override.sh 2>&1) || { printf '%s\n' "$$out" >&2; exit 1; }
	TF_CLI_CONFIG_FILE="$${PWD}/${TF_CONFIG_FILE}" GO111MODULE=on go test -run=TestAcc $(TESTPATH) $(TESTARGS) -p 4 -parallel 8 -timeout 60m -short ./...

mod-clean:
	git restore go.mod
	git restore go.sum
	go mod tidy

test-integration-local: mod-clean test-integration

test-go-licenses:
	cd .. && go version && go install github.com/google/go-licenses@5348b744d0983d85713295ea08a20cca1654a45e # v1.6.0
	$$(go env GOPATH)/bin/go-licenses check ./... --ignore github.com/dnaeon/go-vcr

run-docker:
	docker run -it \
	-v `pwd`:/terraform-google-conversion \
	-v ${GOOGLE_APPLICATION_CREDENTIALS}:/terraform-google-conversion/credentials.json \
	-w /terraform-google-conversion \
	--entrypoint=/bin/bash \
	--env TEST_PROJECT=${PROJECT_ID} \
	--env GOOGLE_APPLICATION_CREDENTIALS=/terraform-google-conversion/credentials.json \
	gcr.io/graphite-docker-images/go-plus;

release:
	./release.sh ${VERSION}

.PHONY: build test test-integration test-go-licenses run-docker release
