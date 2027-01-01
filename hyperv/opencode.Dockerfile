FROM multica-local/claude:vm
USER root
# Install only the portable x86-64 binary on this amd64 guest. Remove the
# other CLI so the daemon advertises just one provider.
RUN npm uninstall -g @anthropic-ai/claude-code && \
    npm install -g --no-audit --no-fund opencode-linux-x64-baseline@1.19.6 && \
    ln -s /usr/local/lib/node_modules/opencode-linux-x64-baseline/bin/opencode /usr/local/bin/opencode && \
    npm cache clean --force
ENV OPENCODE_DISABLE_AUTOUPDATE=true OPENCODE_DISABLE_MODELS_FETCH=true OPENCODE_DISABLE_DEFAULT_PLUGINS=true
USER worker
RUN opencode --version
