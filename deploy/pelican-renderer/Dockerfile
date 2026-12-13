FROM node:24-bookworm-slim
ENV NODE_ENV=production PLAYWRIGHT_BROWSERS_PATH=/opt/browsers HOME=/tmp
WORKDIR /srv/renderer
COPY package*.json ./
RUN npm ci --omit=dev --ignore-scripts && \
    ./node_modules/.bin/playwright-core install --with-deps --no-shell chromium && \
    chmod -R a+rX /opt/browsers && rm -rf /var/lib/apt/lists/*
COPY document.mjs browser.mjs server.mjs ./
USER node
EXPOSE 8080
CMD ["node", "--max-old-space-size=96", "server.mjs"]
