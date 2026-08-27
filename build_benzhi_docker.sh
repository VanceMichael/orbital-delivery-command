#!/bin/bash
set -e

IMAGE_NAME=${1:-orbital-delivery-command-benzhi}
DOCKER_PLATFORM=${2:-linux/amd64}

case "$DOCKER_PLATFORM" in
  linux/amd64|linux/arm64) ;;
  *) echo "unsupported platform: $DOCKER_PLATFORM" >&2; exit 2 ;;
esac

docker build --platform $DOCKER_PLATFORM -f benzhi.Dockerfile -t "$IMAGE_NAME" .

echo ""
echo "Docker image '$IMAGE_NAME' built successfully."
echo "Interactive shell: docker run --rm -it --platform $DOCKER_PLATFORM $IMAGE_NAME"
