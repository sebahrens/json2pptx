# llm-wiki frontmatter schemas

These JSON schemas and Markdown scaffolds are copied from the `schemas/` directory
of llm-wiki 1.2.0 (tag `v1.2.0`, commit `80b8aa55`). They are the engine's built-in schemas, retained with this wiki so registration,
validation and deployment use the same contract. Source:
https://github.com/geronimo-iia/llm-wiki (MIT OR Apache-2.0).

They describe wiki page metadata, not json2pptx slide input. The engine requires
this directory alongside the repository-root `wiki.toml` when registering an
existing wiki. Automatic ingest commits are disabled in that configuration.
