#!/bin/bash
set -e

APP_NAME="woflo"
OUTPUT_DIR="bin"

mkdir -p bin

platforms=(
  "windows/amd64"
  "linux/amd64"
  "darwin/arm64"   # macOS (Apple Silicon)
)

for platform in "${platforms[@]}"; do
  GOOS=${platform%/*}
  GOARCH=${platform#*/}

  mkdir -p "${OUTPUT_DIR}/${GOOS}-${GOARCH}"

  filename="woflo"

  if [ "$GOOS" == "darwin" ]; then
    filename="woflo-darwin-arm64"
  fi

  output_name="${OUTPUT_DIR}/${GOOS}-${GOARCH}/"

  if [ "$GOOS" == "windows" ]; then
    filename+=".exe"
  fi

  echo "Building for ${GOOS}/${GOARCH} → ${filename}"

  env GOOS=$GOOS GOARCH=$GOARCH go build -o "$filename" .

  mv "$filename" "$output_name"

  if [ $? -ne 0 ]; then
    echo "❌ Build failed for ${GOOS}/${GOARCH}"
    exit 1
  fi
done

echo "✅ All builds completed successfully!"