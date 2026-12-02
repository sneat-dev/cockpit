/** Existing Workbench clients use the more specific /v0/desk/* API zone routes. */
export default {
  fetch(request, env) {
    const url = new URL(request.url);
    if (url.hostname === 'desk.sneat.dev') {
      url.protocol = 'https:';
      url.host = 'cockpit.sneat.dev';
      url.port = '';
      return Response.redirect(url, 308);
    }
    return env.ASSETS.fetch(request);
  },
};
