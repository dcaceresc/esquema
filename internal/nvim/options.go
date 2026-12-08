package nvim

import "errors"

// yankLua registra el aviso TextYankPost y notifica a Go el texto copiado con y
// en el registro sin nombre; un registro con nombre no cruza al portapapeles.
const yankLua = `
vim.api.nvim_create_autocmd('TextYankPost', {
  group = vim.api.nvim_create_augroup('esquema_yank', { clear = true }),
  callback = function()
    if vim.v.event.regname ~= '' then
      return
    end
    local text = vim.fn.getreg('"')
    vim.rpcnotify(0, 'esquema_yank', text, vim.v.event.regtype)
  end,
})
`

// definitionLua asigna gd en modo Normal al aviso que abre la definición en
// Esquema, sin mover el cursor ni cambiar el texto. Se instala solo cuando Go
// registra su manejador, así que nunca queda un aviso sin destino.
const definitionLua = `
vim.keymap.set('n', 'gd', function()
  vim.rpcnotify(0, 'esquema_gd')
end, {silent = true})
`

// OnGoDefinition registra el aviso de la asignación gd. La función se invoca
// desde el hilo de notificaciones de RPC: no debe tocar estado de la interfaz.
func (s *Session) OnGoDefinition(fn func()) error {
	if fn == nil {
		return errors.New("nvim: nil definition callback")
	}
	if err := s.v.RegisterHandler("esquema_gd", fn); err != nil {
		return err
	}
	return s.run(func() error {
		return s.v.ExecLua(definitionLua, nil)
	})
}

// OnYank registra la función que recibe el texto copiado con y dentro de la
// sesión aislada. La función se invoca desde el hilo de notificaciones de RPC:
// no debe hacer RPC ni tocar estado de la interfaz directamente.
func (s *Session) OnYank(fn func(text string, regtype string)) error {
	if fn == nil {
		return errors.New("nvim: nil yank callback")
	}
	if err := s.v.RegisterHandler("esquema_yank", fn); err != nil {
		return err
	}
	return s.run(func() error {
		return s.v.ExecLua(yankLua, nil)
	})
}

// Configure conserva las opciones de presentación que controla Esquema.
func (s *Session) Configure(numbers, wrap bool) error {
	return s.run(func() error {
		if _, err := s.snapshot(); err != nil {
			return err
		}
		return s.v.ExecLua(`local numbers, wrap = ...; if vim.fn.has('nvim-0.11') == 0 then error('Neovim 0.11 or newer is required') end; vim.wo.number = numbers; vim.wo.relativenumber = false; vim.wo.wrap = wrap; vim.wo.cursorline = true; vim.o.laststatus = 0; vim.bo.filetype = 'sql'; vim.bo.buftype = 'nofile'; vim.bo.bufhidden = 'hide'; vim.bo.modeline = false; vim.bo.swapfile = false; vim.bo.undofile = false; vim.o.mouse = 'a'
vim.keymap.set({'n', 'x'}, ':', '<Nop>', {silent = true})
vim.keymap.set('o', ':', '<Esc>', {silent = true})`, nil, numbers, wrap)
	})
}
