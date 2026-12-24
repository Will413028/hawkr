SHELL := /bin/bash

PROJECT := Hawkr.xcodeproj
KIT_RESOLVED := HawkrKit/Package.resolved
APP_RESOLVED := $(PROJECT)/project.xcworkspace/xcshareddata/swiftpm/Package.resolved
DERIVED := .build/derived
UI_TEST_RESULT := .build/ui-test.xcresult
XCODEBUILD := xcodebuild -project $(PROJECT) -scheme Hawkr -derivedDataPath $(DERIVED) -disableAutomaticPackageResolution
UI_TEST_DESTINATION := platform=iOS Simulator,name=iPhone 17,OS=26.5

.PHONY: generate check check-resolved lint ui-text test build ui-test

generate:
	bash ../api/generate.sh buf.gen.yaml

check: check-resolved lint ui-text test build

check-resolved:
	git ls-files --error-unmatch $(KIT_RESOLVED) $(APP_RESOLVED)
	set -euo pipefail; \
	pins='.pins[] | "\(.identity) \(.state.version) \(.state.revision)"'; \
	kit=$$(jq -r "$$pins" $(KIT_RESOLVED)); \
	app=$$(jq -r "$$pins" $(APP_RESOLVED)); \
	mismatch=$$(comm -23 <(sort <<<"$$kit") <(sort <<<"$$app")); \
	if [ -n "$$mismatch" ]; then \
		echo "$(KIT_RESOLVED) pins that differ from $(APP_RESOLVED):"; \
		echo "$$mismatch"; \
		exit 1; \
	fi

lint:
	find . -name '*.swift' -not -path '*/.build/*' -not -path '*/gen/*' -print0 | xargs -0 swift format lint --strict

ui-text:
	python3 -B -m unittest scripts/test_check_ui_text.py
	python3 -B scripts/check_ui_text.py

test:
	swift test --package-path HawkrKit --scratch-path .build/kit --force-resolved-versions

build:
	$(XCODEBUILD) -destination 'generic/platform=iOS Simulator' build

ui-test:
	rm -rf $(UI_TEST_RESULT)
	$(XCODEBUILD) -destination '$(UI_TEST_DESTINATION)' -resultBundlePath $(UI_TEST_RESULT) test
