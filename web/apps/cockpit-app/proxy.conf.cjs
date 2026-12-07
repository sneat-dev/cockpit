const target = process.env['COCKPIT_API_PROXY_TARGET'] || 'http://localhost:4300';

module.exports = {
  '/v0/cockpit': {
    target,
    secure: false,
    changeOrigin: true,
  },
};
