# audiovise

**Language:** Go
**Source:** https://arxiv.org/abs/2509.24773
**Estimated lines:** 5500

## Problem

Video creators, game studios, and accessibility platforms need synchronized audio (sound effects AND speech) for video content, but existing tools handle these as separate workflows requiring different models, pipelines, and expertise.

## Solution

AudioVise is a self-hosted API service that accepts video input and generates temporally-synchronized sound effects and speech in a single pass, powered by a unified flow-matching inference engine. It exposes a simple REST/gRPC API with job queuing, webhook callbacks, and per-project billing metering, letting platforms embed video-to-audio generation without managing ML infrastructure. The key innovation is a Go orchestration layer that manages disentangled condition routing (semantic vs temporal) across inference workers, enabling sub-realtime latency on commodity GPUs.

## Expected Files

["main.go","cmd/server/server.go","cmd/worker/worker.go","internal/api/router.go","internal/api/handlers.go","internal/api/middleware.go","internal/api/websocket.go","internal/inference/client.go","internal/inference/scheduler.go","internal/inference/condition_router.go","internal/inference/flow_matching.go","internal/video/decoder.go","internal/video/feature_extractor.go","internal/video/frame_sampler.go","internal/audio/encoder.go","internal/audio/mixer.go","internal/audio/sync.go","internal/queue/jobqueue.go","internal/queue/priority.go","internal/storage/store.go","internal/storage/s3.go","internal/billing/meter.go","internal/billing/usage.go","internal/config/config.go","internal/auth/apikey.go","internal/auth/middleware.go","pkg/sdk/client.go","pkg/sdk/types.go","proto/audiovise.proto","scripts/worker_inference.py","scripts/model_loader.py","scripts/dit_backbone.py","Dockerfile","docker-compose.yml"]
