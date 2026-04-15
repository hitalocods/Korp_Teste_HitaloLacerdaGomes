import { Component, OnInit, inject } from '@angular/core';
import { CommonModule } from '@angular/common';
import { FormsModule } from '@angular/forms';
import { MatButtonModule } from '@angular/material/button';
import { MatCardModule } from '@angular/material/card';
import { MatFormFieldModule } from '@angular/material/form-field';
import { MatInputModule } from '@angular/material/input';
import { MatListModule } from '@angular/material/list';
import { ApiService } from '../../services/api';

@Component({
  selector: 'app-produtos',
  standalone: true,
  imports: [
    CommonModule,
    FormsModule,
    MatButtonModule,
    MatCardModule,
    MatFormFieldModule,
    MatInputModule,
    MatListModule
  ],
  templateUrl: './produtos.html',
  styleUrl: './produtos.css'
})
export class ProdutosComponent implements OnInit {
  private api = inject(ApiService);

  produtos: any[] = [];
  erro = '';
  sucesso = '';
  salvando = false;
  excluindoId: number | null = null;

  novoProduto = {
    codigo: '',
    descricao: '',
    saldo: null as number | null
  };

  ngOnInit(): void {
    this.carregar();
  }

  carregar(): void {
    this.api.getProdutos().subscribe({
      next: (res: any) => {
        this.produtos = res;
      },
      error: (err) => {
        console.error('Erro ao carregar produtos', err);
      }
    });
  }

  salvar(): void {
    this.erro = '';
    this.sucesso = '';

    if (
      !this.novoProduto.codigo.trim() ||
      !this.novoProduto.descricao.trim() ||
      this.novoProduto.saldo === null ||
      this.novoProduto.saldo < 0
    ) {
      this.erro = 'Preencha código, descrição e saldo corretamente.';
      return;
    }

    this.salvando = true;

    const payload = {
      codigo: this.novoProduto.codigo,
      descricao: this.novoProduto.descricao,
      saldo: this.novoProduto.saldo
    };

    this.api.criarProduto(payload).subscribe({
      next: () => {
        this.salvando = false;
        this.sucesso = 'Produto cadastrado com sucesso.';

        this.novoProduto = {
          codigo: '',
          descricao: '',
          saldo: null
        };

        this.carregar();
      },
      error: (err) => {
        this.salvando = false;
        this.erro = err?.error?.error || 'Erro ao salvar produto.';
        console.error(err);
      }
    });
  }

  excluir(id: number): void {
    this.erro = '';
    this.sucesso = '';

    if (!confirm('Deseja realmente excluir este produto?')) {
      return;
    }

    this.excluindoId = id;
    this.api.excluirProduto(id).subscribe({
      next: () => {
        this.excluindoId = null;
        this.sucesso = 'Produto excluído com sucesso.';
        this.carregar();
      },
      error: (err) => {
        this.excluindoId = null;
        this.erro = err?.error?.error || 'Erro ao excluir produto.';
        console.error(err);
      }
    });
  }

}