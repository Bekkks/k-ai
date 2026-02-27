(function () {
  const productsJson = document.getElementById('productsJson');
  const btnProducts = document.getElementById('btnProducts');
  const productsStatus = document.getElementById('productsStatus');
  const chatLog = document.getElementById('chatLog');
  const chatInput = document.getElementById('chatInput');
  const btnChat = document.getElementById('btnChat');

  function setProductsStatus(text, isError) {
    productsStatus.textContent = text;
    productsStatus.className = 'status' + (isError ? ' err' : '');
  }

  btnProducts.addEventListener('click', async function () {
    let body;
    try {
      body = JSON.parse(productsJson.value.trim());
    } catch (e) {
      setProductsStatus('Ошибка: неверный JSON', true);
      return;
    }
    if (!body.products || !Array.isArray(body.products) || body.products.length === 0) {
      setProductsStatus('Нужен объект с массивом "products"', true);
      return;
    }
    btnProducts.disabled = true;
    setProductsStatus('Отправка…');
    try {
      const res = await fetch('/products', {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify(body),
      });
      if (!res.ok) {
        const t = await res.text();
        throw new Error(t || res.statusText);
      }
      setProductsStatus('Готово');
    } catch (e) {
      setProductsStatus('Ошибка: ' + e.message, true);
    } finally {
      btnProducts.disabled = false;
    }
  });

  function addMessage(who, text) {
    const div = document.createElement('div');
    div.className = 'msg ' + who;
    div.innerHTML = '<div class="who">' + (who === 'user' ? 'Вы' : 'Ассистент') + '</div><div class="text"></div>';
    div.querySelector('.text').textContent = text;
    chatLog.appendChild(div);
    chatLog.scrollTop = chatLog.scrollHeight;
  }

  btnChat.addEventListener('click', sendChat);
  chatInput.addEventListener('keydown', function (e) {
    if (e.key === 'Enter') sendChat();
  });

  async function sendChat() {
    const text = chatInput.value.trim();
    if (!text) return;
    chatInput.value = '';
    addMessage('user', text);
    btnChat.disabled = true;
    try {
      const res = await fetch('/chat', {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({ message: text }),
      });
      if (!res.ok) {
        const t = await res.text();
        throw new Error(t || res.statusText);
      }
      const data = await res.json();
      addMessage('assistant', data.reply || '');
    } catch (e) {
      addMessage('assistant', 'Ошибка: ' + e.message);
    } finally {
      btnChat.disabled = false;
    }
  }
})();
