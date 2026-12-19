const token = window.location.hash.slice(1);
const status = document.querySelector("#status");
const note = document.querySelector("#note");
const blocks = document.querySelector("#blocks");

const images = new Set(["image/jpeg", "image/png", "image/webp", "image/gif"]);
const extensions = new Map([
  ["image/jpeg", "jpg"], ["image/png", "png"], ["image/webp", "webp"],
  ["image/gif", "gif"], ["application/pdf", "pdf"],
]);

const marks = new Map([
  ["\uE000", ["strong", "\uE001"]],
  ["\uE002", ["em", "\uE003"]],
  ["\uE004", ["u", "\uE005"]],
  ["\uE006", ["s", "\uE007"]],
]);

function appendText(parent, text) {
  const parts = text.split(/([\uE000-\uE007])/u);
  const lastPositions = new Map();
  parts.forEach((part, index) => {
    if (/^[\uE001\uE003\uE005\uE007]$/u.test(part)) {
      lastPositions.set(part, index);
    }
  });

  const stack = [];
  let node = parent;
  for (const [index, part] of parts.entries()) {
    const mark = marks.get(part);
    if (mark) {
      const [tag, close] = mark;
      if (stack.length < 64 && lastPositions.get(close) > index) {
        const child = document.createElement(tag);
        node.append(child);
        stack.push({ parent: node, close });
        node = child;
      }
    } else if (stack.at(-1)?.close === part) {
      node = stack.pop().parent;
    } else if (!/^[\uE000-\uE007]$/u.test(part)) {
      node.append(document.createTextNode(part));
    }
  }
}

function get(path) {
  return fetch(path, {
    credentials: "omit",
    cache: "no-store",
    headers: { Authorization: `Bearer ${token}` },
  });
}

async function getAttachment(id) {
  const response = await get(`/api/public/shared-note/attachments/${encodeURIComponent(id)}`);
  if (!response.ok) throw new Error("Вложение недоступно");
  const file = await response.blob();
  if (!extensions.has(file.type)) throw new Error("Вложение недоступно");
  return file;
}

const imageObserver = new IntersectionObserver((entries, observer) => {
  for (const entry of entries) {
    if (!entry.isIntersecting) continue;
    observer.unobserve(entry.target);
    showImage(entry.target);
  }
}, { rootMargin: "200px" });

async function showImage(figure) {
  try {
    const file = await getAttachment(figure.dataset.attachmentId);
    if (!images.has(file.type)) throw new Error("Изображение недоступно");

    const img = document.createElement("img");
    const src = URL.createObjectURL(file);
    const release = () => URL.revokeObjectURL(src);

    img.alt = figure.dataset.alt || "";
    img.addEventListener("load", release, { once: true });
    img.addEventListener("error", () => {
      release();
      figure.textContent = "Изображение недоступно";
    }, { once: true });
    img.src = src;
    figure.prepend(img);
  } catch {
    figure.textContent = "Изображение недоступно";
  }
}

function renderBlock(block) {
  if (block.type === "image" && block.attachment_id) {
    const figure = document.createElement("figure");
    figure.dataset.attachmentId = block.attachment_id;
    figure.dataset.alt = block.text;
    if (block.text) {
      const caption = document.createElement("figcaption");
      appendText(caption, block.text);
      figure.append(caption);
    }
    imageObserver.observe(figure);
    return figure;
  }

  if (block.type === "file" && block.attachment_id) {
    const line = document.createElement("p");
    const button = document.createElement("button");
    button.type = "button";
    button.textContent = block.text || "Скачать вложение";

    button.addEventListener("click", async () => {
      button.disabled = true;
      try {
        const file = await getAttachment(block.attachment_id);
        const src = URL.createObjectURL(file);
        const link = document.createElement("a");
        link.href = src;
        link.download = `attachment.${extensions.get(file.type)}`;
        document.body.append(link);
        link.click();
        link.remove();
        window.setTimeout(() => URL.revokeObjectURL(src), 30_000);
      } catch {
        button.textContent = "Вложение недоступно. Повторить";
      } finally {
        button.disabled = false;
      }
    });
    line.append(button);
    return line;
  }

  const tags = { heading: "h2", subtitle: "h3", quote: "blockquote" };
  const element = document.createElement(tags[block.type] || "p");
  const fallback = {
    image: "Изображение недоступно",
    file: "Вложение недоступно",
    subnote: "Дочерняя заметка",
  };
  if (block.type === "checklist") {
    element.append(block.checked ? "☑ " : "☐ ");
  }
  appendText(element, block.text || fallback[block.type] || "");
  return element;
}

async function loadNote() {
  if (!/^[A-Za-z0-9_-]{43}$/.test(token)) {
    status.textContent = "Ссылка недоступна";
    return;
  }
  try {
    const response = await get("/api/public/shared-note");
    if (response.status === 404) {
      status.textContent = "Ссылка недоступна";
      return;
    }
    if (!response.ok) throw new Error("Не удалось загрузить заметку");
    const data = await response.json();

    const title = data.title || "Без названия";
    document.querySelector("#title").textContent = data.icon ? `${data.icon} ${title}` : title;

    let list = null;
    for (const block of data.blocks) {
      if (block.type === "bulleted" || block.type === "numbered") {
        const tag = block.type === "bulleted" ? "ul" : "ol";
        if (!list || list.localName !== tag) {
          list = document.createElement(tag);
          blocks.append(list);
        }
        const item = document.createElement("li");
        appendText(item, block.text);
        list.append(item);
      } else {
        list = null;
        blocks.append(renderBlock(block));
      }
    }
    status.hidden = true;
    note.hidden = false;
  } catch {
    status.textContent = "Не удалось загрузить заметку. Обновите страницу.";
  }
}

loadNote();
