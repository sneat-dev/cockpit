const target = process.env['CONSOLE_API_PROXY_TARGET'] || 'http://localhost:4300';

module.exports = {
  '/v0/console': {
    target,
    secure: false,
    changeOrigin: true,
  },
};
