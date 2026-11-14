# Public GLM5.3 offline tokenizer candidate — discovery, not installation

2026-10-15. Public web discovery authorized as preparation; one Kenari web search returned billed cost Rp0. URLs read using local MCP fetch. No private payload transmitted, inference, package/tokenizer installation or credential read.

## Candidate now concretely identified

Official publisher repository public metadata: https://huggingface.co/api/models/zai-org/GLM-5.3 (response prefix read; large config truncated, not claimed fully inspected). It identifies author zai-org, public/gated=false, revision `ba32f8c19c8738e2c57c71798c601d477a7bf844`.

Pinned file metadata page read in full:
https://huggingface.co/zai-org/GLM-5.3/blob/ba32f8c19c8738e2c57c71798c601d477a7bf844/tokenizer.json

- Published file size20.2MB (rounded metadata, not exact downloaded size).
- Published SHA256 `19e773648cb4e65de8660ea6365e10acca112d42a854923df93db4a6f333a82d`.
- Xet hash `961c851c73a3e1f213cece750e312f56f35412b14dd461536a2b2b9abc19aa33` is distinct from SHA256; do not confuse them.
- File body NOT downloaded/hashed locally; publisher metadata is a claim, not local integrity proof.

Pinned tokenizer config read in full:
https://huggingface.co/zai-org/GLM-5.3/raw/ba32f8c19c8738e2c57c71798c601d477a7bf844/tokenizer_config.json

States backend `tokenizers`, tokenizer_class `TokenizersBackend`, model_max_length1048576, explicit system/user/assistant/sop/eop special tokens. This supports identifying an offline candidate, not proof the hosted Coding Plan service uses identical template/tokenizer revision.

Pinned LICENSE read in full:
https://huggingface.co/zai-org/GLM-5.3/raw/ba32f8c19c8738e2c57c71798c601d477a7bf844/LICENSE

GLM5.3 License permits use/copy/modify/distribute subject to notice/applicable laws and additional large Model-as-a-Service business condition; AS IS. Not a substitute for Coding Plan service terms. No model weights needed for offline tokenization.

## Actual local capability evidence

Python import discovery found transformers, tokenizers, tiktoken and sentencepiece unavailable. Node current-resolution checks found @huggingface/tokenizers, @huggingface/transformers, @xenova/transformers, tokenizers, tiktoken and js-tiktoken unavailable. This is bounded resolution evidence, not an exhaustive machine-wide search or proof mini has no cached tokenizer. PM consultation requests already-installed offline artifact evidence before proposing any new install.

## Remaining action boundary

If PM finds an existing compatible permitted tokenizer, use it without redundant user approval inside preparation scope. Otherwise a minimal new-tooling decision could authorize only pinned tokenizer artifact/config/license and a specified compatible offline tokenizer runtime in an isolated environment, zero model weights/inference/private upload and no credential/model/config changes. Runtime version/source/wheel/hash/size still need evidence before presenting an exact install authorization; do not silently download/install now. Even exact public-tokenizer text count must separate unknown service framing and deployed-tokenizer equivalence from a measured fit claim.
