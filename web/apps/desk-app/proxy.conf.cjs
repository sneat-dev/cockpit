const target = process.env['DESK_API_PROXY_TARGET'] || 'http://localhost:4300';

module.exports = {
  '/v0/desk': {
    target,
    secure: false,
    changeOrigin: true,
  },
};
