#!/bin/bash
set -e
VERSION="1.19.2"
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
    find /tmp/onnxruntime-linux-x64-${VERSION} -name "libonnxruntime.so.*" -exec cp {} "$LIB_DIR/" \;
    rm "/tmp/onnxruntime-${VERSION}.tgz"
    rm -rf /tmp/onnxruntime-linux-x64-${VERSION}
fi

echo "Creating symlink lib/onnxruntime.so -> lib/libonnxruntime.so.${VERSION}"
ln -sf "$LIB_DIR/libonnxruntime.so.${VERSION}" "$LIB_DIR/onnxruntime.so"
