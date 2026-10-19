#!/bin/bash
set -e
VERSION="1.23.0"
URL="https://github.com/microsoft/onnxruntime/releases/download/v${VERSION}/onnxruntime-linux-x64-${VERSION}.tgz"
LIB_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")/../lib" && pwd)"

mkdir -p "$LIB_DIR"

if [ -f "$LIB_DIR/libonnxruntime.so.${VERSION}" ]; then
    echo "Official ORT v${VERSION} already installed in $LIB_DIR."
else
    echo "Downloading ORT v${VERSION}..."
    curl -L "$URL" -o "/tmp/onnxruntime-${VERSION}.tgz"
    echo "Extracting to $LIB_DIR..."
    tar -xzf "/tmp/onnxruntime-${VERSION}.tgz" -C /tmp
    # Copy the specific versioned file and keep it in LIB_DIR
    find /tmp/onnxruntime-linux-x64-${VERSION} -name "libonnxruntime.so.${VERSION}" -exec cp {} "$LIB_DIR/" \;
    rm "/tmp/onnxruntime-${VERSION}.tgz"
    rm -rf /tmp/onnxruntime-linux-x64-${VERSION}
fi

echo "Setting up symlinks in $LIB_DIR..."
# Use relative symlinks for portability
cd "$LIB_DIR"
ln -sfn "libonnxruntime.so.${VERSION}" onnxruntime.so
ln -sfn "libonnxruntime.so.${VERSION}" libonnxruntime.so.1
ln -sfn "libonnxruntime.so.${VERSION}" libonnxruntime.so

echo "ORT v${VERSION} installation complete."
