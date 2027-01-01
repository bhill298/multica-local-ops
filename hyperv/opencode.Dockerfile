FROM multica-local/claude:vm
USER root
# Pin the official Linux x64 baseline build. Keep only one provider CLI.
ENV OPENCODE_VERSION=2.7.0
RUN npm uninstall -g @anthropic-ai/claude-code && \
    curl --proto '=https' --proto-redir '=https' -fsSL --retry 2 \
        "https://github.com/anomalyco/opencode/releases/download/v${OPENCODE_VERSION}/opencode-linux-x64-baseline.tar.gz" \
        -o /tmp/opencode.tar.gz && \
    echo 'da3079ad0a80fa2c4c751ac5a14e1d6f7877f2529cbc417a039fe563e7171c60  /tmp/opencode.tar.gz' | sha256sum -c - && \
    mkdir /tmp/opencode-release && tar -xzf /tmp/opencode.tar.gz -C /tmp/opencode-release && \
    install -m 0755 /tmp/opencode-release/opencode /usr/local/bin/opencode && \
    rm -rf /tmp/opencode-release /tmp/opencode.tar.gz
ENV OPENCODE_DISABLE_AUTOUPDATE=true OPENCODE_DISABLE_MODELS_FETCH=true OPENCODE_DISABLE_DEFAULT_PLUGINS=true
USER worker
RUN test "$(opencode --version)" = "opencode v${OPENCODE_VERSION}"
