import { defineRailway, project, service } from "railway/iac";

// Railway Infrastructure as Code for the production service. It replaced
// railway.json (Config as Code is unsupported from 2026-12-01). Railway does
// not read this file on deploy: after changing it, run `railway config plan`
// and `railway config apply` (docs/DEPLOY.md). Variables stay in Railway and
// are never written here.

// This repository manages only its own resources in the environment.
// See https://docs.railway.com/infrastructure-as-code#multi-repo-projects
export const partial = "uplumo";

export default defineRailway(() => {
  const uplumo = service("uplumo", {
    build: { builder: "DOCKERFILE", dockerfilePath: "Dockerfile" },
    deploy: {
      // Railway routes traffic only after Postgres and Redis answer.
      healthcheckPath: "/readyz",
      healthcheckTimeout: 120,
      // Restart type stays Railway's default, ON_FAILURE: declaring it makes
      // plan show a change forever, as Railway stores the default as null.
      restartPolicyMaxRetries: 5,
    },
    replicas: { "asia-southeast1-eqsg3a": 1 },
    domains: ["uplumo.com"],
  });

  return project("jubilant-kindness", {
    variables: { managed: false },
    resources: [uplumo],
  });
});
