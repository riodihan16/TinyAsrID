/** @type {import('tailwindcss').Config} */
export default {
  content: ["./index.html", "./src/**/*.{ts,tsx}"],
  theme: {
    extend: {
      fontFamily: {
        sans: ['"Manrope Variable"', "Manrope", '"Segoe UI"', "sans-serif"],
        mono: ['"JetBrains Mono Variable"', '"JetBrains Mono"', "Consolas", "monospace"],
      },
      colors: {
        ink: {
          950: "#09090b",
          900: "#0c0c0f",
          850: "#101014",
          800: "#15151a",
          750: "#1a1a21",
          700: "#22222b",
          600: "#2d2d38",
        },
        signal: {
          DEFAULT: "#c8f751",
          300: "#dbfb8d",
          400: "#c8f751",
          500: "#b4e63b",
          600: "#8dbb24",
        },
        coral: "#ff6b5e",
        amber: "#f5b942",
      },
      boxShadow: {
        glow: "0 0 70px -18px rgba(200, 247, 81, 0.55)",
        "glow-strong": "0 0 90px -10px rgba(200, 247, 81, 0.65)",
        panel: "0 24px 60px -30px rgba(0, 0, 0, 0.9)",
      },
      keyframes: {
        "pulse-ring": {
          "0%": { transform: "scale(1)", opacity: "0.55" },
          "80%, 100%": { transform: "scale(1.55)", opacity: "0" },
        },
        "wave": {
          "0%, 100%": { transform: "scaleY(0.28)" },
          "50%": { transform: "scaleY(1)" },
        },
        "fade-up": {
          "0%": { opacity: "0", transform: "translateY(6px)" },
          "100%": { opacity: "1", transform: "translateY(0)" },
        },
        "caret-blink": {
          "0%, 70%, 100%": { opacity: "1" },
          "20%, 50%": { opacity: "0.2" },
        },
      },
      animation: {
        "pulse-ring": "pulse-ring 2.2s cubic-bezier(0.2, 0.6, 0.3, 1) infinite",
        wave: "wave 1.1s ease-in-out infinite",
        "fade-up": "fade-up 0.28s ease-out both",
        "caret-blink": "caret-blink 1.2s ease-in-out infinite",
      },
    },
  },
  plugins: [],
};
