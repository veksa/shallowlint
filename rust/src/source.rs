//! A source file: its text, a line table for positions in UTF-16 code units, and its syntax tree.

use proc_macro2::Span;

pub struct SourceFile {
    /// Path relative to the root, with `/`.
    pub rel: String,
    pub text: String,
    /// Byte offset where each line starts.
    line_starts: Vec<usize>,
    /// UTF-16 offset where each line starts.
    line_starts16: Vec<usize>,
    /// Bytes stripped before parsing (a byte order mark): spans are relative to the rest.
    base: usize,
    pub ast: Option<syn::File>,
    pub error: Option<String>,
    /// Marked `@generated` near the top: read for names, its items and references left out.
    pub generated: bool,
}

impl SourceFile {
    pub fn parse(rel: String, text: String) -> SourceFile {
        let mut line_starts = vec![0];
        let mut line_starts16 = vec![0];
        let mut units = 0;
        for (i, c) in text.char_indices() {
            units += c.len_utf16();
            if c == '\n' {
                line_starts.push(i + 1);
                line_starts16.push(units);
            }
        }
        let base = if text.starts_with('\u{feff}') { 3 } else { 0 };
        let mut body = text[base..].to_string();
        // A shebang line is blanked rather than cut, so offsets stay those of the file.
        if body.starts_with("#!") && !body.starts_with("#![") {
            let end = body.find('\n').unwrap_or(body.len());
            body.replace_range(..end, &" ".repeat(end));
        }
        let head: String = text.chars().take(2000).collect();
        let generated = head.contains("@generated");
        let (ast, error) = match syn::parse_file(&body) {
            Ok(file) => (Some(file), None),
            Err(e) => {
                let at = e.span().start();
                (None, Some(format!("{}:{}: {}", at.line, at.column + 1, e)))
            }
        };
        SourceFile { rel, text, line_starts, line_starts16, base, ast, error, generated }
    }

    /// Byte offset of a span's start in the file.
    pub fn byte(&self, span: Span) -> usize {
        span.byte_range().start + self.base
    }

    pub fn byte_end(&self, span: Span) -> usize {
        span.byte_range().end + self.base
    }

    /// 1-based line, 1-based column in UTF-16 code units, and the UTF-16 offset of a byte offset.
    pub fn pos(&self, byte: usize) -> (usize, usize, usize) {
        let byte = byte.min(self.text.len());
        let line = match self.line_starts.binary_search(&byte) {
            Ok(i) => i,
            Err(i) => i - 1,
        };
        let start = self.line_starts[line];
        let col: usize = self.text.get(start..byte).map(|s| s.encode_utf16().count()).unwrap_or(0);
        (line + 1, col + 1, self.line_starts16[line] + col)
    }

    pub fn line(&self, byte: usize) -> usize {
        self.pos(byte).0
    }
}
