/** @type {import('next').NextConfig} */
const nextConfig = {
  // Static export to ./out, embedded into the Go server and the Wails desktop app.
  output: 'export',
  reactStrictMode: true,
};

export default nextConfig;
