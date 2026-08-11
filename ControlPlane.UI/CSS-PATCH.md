# App.css additions

Add these rules to `ControlPlane.UI/src/App.css` (e.g. near `.eyebrow`):

```css
.auth-brand {
  display: flex;
  align-items: center;
  gap: 10px;
  margin-bottom: 20px;
}

.auth-brand img {
  display: block;
}

.auth-brand span {
  font-size: 20px;
  font-weight: 800;
  color: #f5f7fb;
  letter-spacing: -0.01em;
}

.hero-brand {
  display: flex;
  align-items: center;
  gap: 8px;
}

.hero-brand .eyebrow {
  margin: 0;
}
```

No other rules change — `.eyebrow`, `.hero`, `.card`, etc. stay as-is.
