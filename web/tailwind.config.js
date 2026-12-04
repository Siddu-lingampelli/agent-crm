/** @type {import('tailwindcss').Config} */
export default {
  darkMode: ['selector', '.dark'],
  content: [
    "./index.html",
    "./src/**/*.{js,ts,jsx,tsx}",
  ],
  theme: {
    extend: {
      colors: {
        primary: '#FF5A1F',
      }
    },
  },
  plugins: [],
}