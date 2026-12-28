import type { NextConfig } from "next";

const config: NextConfig = {
  devIndicators: false,
  // Keep next dev from writing project instructions into the checkout.
  agentRules: false,
  experimental: { agentUpgrade: false },
};

export default config;
