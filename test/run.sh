#!/usr/bin/env bash
set -euo pipefail
cd "$(dirname "$0")/.."; mkdir -p build/test
javac -d build/test app/src/com/loctamp/app/{Ev,Report}.java test/ReportTest.java
TZ=UTC java -cp build/test com.loctamp.app.ReportTest
