# SPDX-License-Identifier: Apache-2.0

ifeq ($(OS),Windows_NT)
    # On Windows, GNU Make defaults to cmd.exe unless sh.exe is on PATH.
    # When running outside Git Bash / MSYS2 (e.g. native cmd.exe or PowerShell),
    # locate Git for Windows to provide a POSIX shell and core utilities
    # (rm, mkdir -p, curl, mktemp, etc.).
    ifeq ($(shell where sh.exe 2>nul),)
        GIT_ROOT := $(strip $(shell for /f "delims=" %%i in ('where git.exe 2^>nul') do @if exist "%%~dpi..\bin\sh.exe" (for %%j in ("%%~dpi..") do @echo %%~sj & exit /b)))
        ifeq ($(GIT_ROOT),)
            GIT_ROOT := $(strip $(shell for %%i in ("%ProgramW6432%\Git" "%ProgramFiles%\Git" "%ProgramFiles(x86)%\Git" "%LOCALAPPDATA%\Programs\Git") do @if exist "%%~i\bin\sh.exe" (echo %%~si & exit /b)))
        endif
        ifneq ($(GIT_ROOT),)
            GIT_ROOT := $(subst \,/,$(GIT_ROOT))
            ifneq ($(word 2,$(GIT_ROOT)),)
                $(warning Git path '$(GIT_ROOT)' contains spaces and lacks an 8.3 short name; recipes may fail. Set SHELL to a short path manually if needed.)
            endif
            export PATH := $(GIT_ROOT)/usr/bin;$(GIT_ROOT)/bin;$(PATH)
            SHELL := $(GIT_ROOT)/bin/sh.exe
        endif
    endif
endif

all: tidy cuefmtcheck lintcue lintinsights gofmtcheck govet test

#
# SCHEMA VALIDATION TESTS
#

# -count=1: the tests read the *.cue schemas at runtime, which Go's test cache
# cannot track, so cached passes can go stale against edited schemas.
test:
	@echo "  >  Running schema validation tests ..."
	@cd test && go test -v -count=1 ./...
	@cd cmd && go test -v -count=1 ./...
	@echo "  >  Schema validation tests complete."


#
# GO TOOLING
#

gofmtcheck:
	@echo "  >  Verifying Go formatting ..."
	@unformatted="$$(gofmt -l cmd test)" || { echo "Error: gofmt failed (see errors above)."; exit 1; }; \
	if [ -n "$$unformatted" ]; then \
		echo "Error: these Go files are not gofmt-formatted. Run 'gofmt -w cmd test' and commit the changes:"; \
		echo "$$unformatted"; \
		exit 1; \
	fi
	@echo "  >  Go formatting OK."

govet:
	@echo "  >  Running go vet ..."
	@cd cmd && go vet ./...
	@cd test && go vet ./...
	@echo "  >  go vet complete."

#
# CUE DEVELOPMENT TOOLS
#

tidy:
	@echo "  >  Tidying cue.mod ..."
	@cue mod tidy

tidycheck: tidy
	@echo "  >  Checking CUE module tidiness ..."
	@if [ -n "$$(git status --porcelain cue.mod 2>/dev/null)" ]; then \
		echo "Error: cue.mod is not tidy. Please run 'make tidy' and commit the changes."; \
		git diff cue.mod; \
		exit 1; \
	fi
	@echo "  >  CUE module is tidy."

cuefmtcheck:
	@echo "  >  Verifying CUE formatting ..."
	@cue fmt --check --files .

lintcue:
	@echo "  >  Linting CUE files (with module support) ..."
	@cue eval . --all-errors

#
# SECURITY INSIGHTS VALIDATION
#
lintinsights:
	@echo "  >  Linting security-insights.yml ..."
	@curl -O --silent https://raw.githubusercontent.com/ossf/security-insights-spec/refs/tags/v2.1.0/schema.cue
	@cue vet -d '#SecurityInsights' security-insights.yml schema.cue
	@rm schema.cue
	@echo "  >  Linting security-insights.yml complete."

#
# GENERATE OPENAPI FROM SCHEMAS
#
# The website (github.com/gemaraproj/website) generates its reference pages
# by running the cmd/ CLI against a checkout of this repo; downstream type
# generation (e.g. gemara-react) consumes generated/openapi.yaml.
#

GENERATED_DIR := generated
OPENAPI_YAML := $(GENERATED_DIR)/openapi.yaml
JSON_SCHEMA := $(GENERATED_DIR)/gemara-v1.schema.json
MANIFEST_JSON := $(GENERATED_DIR)/schema-manifest.json

genopenapi:
	@echo "  >  Converting CUE schema to OpenAPI ..."
	@mkdir -p "$(GENERATED_DIR)"
	@case "$(OPENAPI_YAML)" in /*|[A-Za-z]:/*|[A-Za-z]:\\*) out="$(OPENAPI_YAML)" ;; *) out="../$(OPENAPI_YAML)" ;; esac; \
	case "$(MANIFEST_JSON)" in /*|[A-Za-z]:/*|[A-Za-z]:\\*) man="$(MANIFEST_JSON)" ;; *) man="../$(MANIFEST_JSON)" ;; esac; \
	cd cmd && go run . cue2openapi --schema .. --output "$$out" --manifest "$$man"
	@echo "  >  OpenAPI schema generation complete!"

genjsonschema:
	@echo "  >  Converting CUE schema to JSON Schema ..."
	@mkdir -p "$(GENERATED_DIR)"
	@case "$(JSON_SCHEMA)" in /*|[A-Za-z]:/*|[A-Za-z]:\\*) out="$(JSON_SCHEMA)" ;; *) out="../$(JSON_SCHEMA)" ;; esac; \
	cd cmd && go run . cue2jsonschema --schema .. --output "$$out"
	@echo "  >  JSON Schema generation complete!"

#
# TEST BACKWARD COMPATIBILITY
#
# Repo whose releases hold the v1 baseline OpenAPI asset.
REPO ?= gemaraproj/gemara

# The tag filter matches the dot as [.] rather than \\. because on Windows,
# Git Bash's sh drops one backslash from the recipe make hands it (see #527).
breaking-check:
	@echo "  >  Checking for breaking schema changes ..."
	@filter='.[] | select(.prerelease == false) | select(.tag_name | test("^v1[.]")) | select(any(.assets[]?; .name == "openapi.yaml")) | .tag_name'; \
	tags=$$(gh api "repos/$(REPO)/releases" --paginate --jq "$$filter") \
		|| { echo "  >  ERROR: failed to query releases from $(REPO); aborting breaking-change check" >&2; exit 1; }; \
	tag=$$(printf '%s\n' "$$tags" | sort -V | tail -n1); \
	if [ -z "$$tag" ]; then \
		echo "  >  No v1 baseline release with an openapi.yaml asset found; skipping breaking-change check"; \
		exit 0; \
	fi; \
	echo "  >  Comparing against v1 baseline $$tag"; \
	tmp=$$(mktemp -d); \
	trap 'rm -rf "$$tmp"' EXIT; \
	gh release download "$$tag" --repo "$(REPO)" --pattern openapi.yaml --dir "$$tmp" \
		|| { echo "  >  ERROR: failed to download baseline asset for $$tag" >&2; exit 1; }; \
	allow=""; \
	if [ -f .oasdiff-allow ]; then allow="--allow ../.oasdiff-allow"; fi; \
	( cd cmd && go run . breaking-check --schema .. --base "$$tmp/openapi.yaml" $$allow )
	@echo "  >  Backward compatibility check complete."

#
# REMOVE GENERATED FILES
#

cleanup:
	@echo "  >  Removing generated files..."
	@rm -rf "$(GENERATED_DIR)"
	@echo "  >  Cleanup complete!"

.PHONY: tidy tidycheck cuefmtcheck lintcue lintinsights gofmtcheck govet test breaking-check cleanup genopenapi genjsonschema
