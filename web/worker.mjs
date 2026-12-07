/** Workbench clients use the more specific /v0/cockpit/* API zone route. */
export default {
  fetch(request, env) {
    return env.ASSETS.fetch(request);
  },
};
