// Code generated - DO NOT EDIT.
// This file is a generated binding and any manual changes will be lost.

package settle

import (
	"context"
	"errors"
	"math/big"
	"strings"
	"time"

	ethereum "github.com/ethereum/go-ethereum"
	"github.com/ethereum/go-ethereum/accounts/abi"
	"github.com/ethereum/go-ethereum/accounts/abi/bind"
	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/core/types"
	"github.com/ethereum/go-ethereum/event"
)

// Reference imports to suppress errors if they are not otherwise used.
var (
	_ = errors.New
	_ = big.NewInt
	_ = strings.NewReader
	_ = ethereum.NotFound
	_ = bind.Bind
	_ = common.Big1
	_ = types.BloomLookup
	_ = event.NewSubscription
	_ = abi.ConvertType
	_ = time.Tick
	_ = context.Background
)

// SettleSettlementBatch is an auto generated low-level Go binding around an user-defined struct.
type SettleSettlementBatch struct {
	BatchId     [32]byte
	Trades      []SettleTrade
	Timestamp   *big.Int
	OperatorSig []byte
}

// SettleTrade is an auto generated low-level Go binding around an user-defined struct.
type SettleTrade struct {
	TradeId     [32]byte
	Maker       common.Address
	Taker       common.Address
	BaseToken   common.Address
	QuoteToken  common.Address
	BaseAmount  *big.Int
	QuoteAmount *big.Int
	MakerFee    *big.Int
	TakerFee    *big.Int
	IsBuy       bool
}

// SettleMetaData contains all meta data concerning the Settle contract.
var SettleMetaData = &bind.MetaData{
	ABI: "[{\"type\":\"constructor\",\"inputs\":[{\"name\":\"_operator\",\"type\":\"address\",\"internalType\":\"address\"},{\"name\":\"_vault\",\"type\":\"address\",\"internalType\":\"addresspayable\"},{\"name\":\"_feeWallet\",\"type\":\"address\",\"internalType\":\"address\"}],\"stateMutability\":\"nonpayable\"},{\"type\":\"function\",\"name\":\"BATCH_TYPEHASH\",\"inputs\":[],\"outputs\":[{\"name\":\"\",\"type\":\"bytes32\",\"internalType\":\"bytes32\"}],\"stateMutability\":\"view\"},{\"type\":\"function\",\"name\":\"TRADE_TYPEHASH\",\"inputs\":[],\"outputs\":[{\"name\":\"\",\"type\":\"bytes32\",\"internalType\":\"bytes32\"}],\"stateMutability\":\"view\"},{\"type\":\"function\",\"name\":\"batchSettle\",\"inputs\":[{\"name\":\"_batch\",\"type\":\"tuple\",\"internalType\":\"structSettle.SettlementBatch\",\"components\":[{\"name\":\"batchId\",\"type\":\"bytes32\",\"internalType\":\"bytes32\"},{\"name\":\"trades\",\"type\":\"tuple[]\",\"internalType\":\"structSettle.Trade[]\",\"components\":[{\"name\":\"tradeId\",\"type\":\"bytes32\",\"internalType\":\"bytes32\"},{\"name\":\"maker\",\"type\":\"address\",\"internalType\":\"address\"},{\"name\":\"taker\",\"type\":\"address\",\"internalType\":\"address\"},{\"name\":\"baseToken\",\"type\":\"address\",\"internalType\":\"address\"},{\"name\":\"quoteToken\",\"type\":\"address\",\"internalType\":\"address\"},{\"name\":\"baseAmount\",\"type\":\"uint256\",\"internalType\":\"uint256\"},{\"name\":\"quoteAmount\",\"type\":\"uint256\",\"internalType\":\"uint256\"},{\"name\":\"makerFee\",\"type\":\"uint256\",\"internalType\":\"uint256\"},{\"name\":\"takerFee\",\"type\":\"uint256\",\"internalType\":\"uint256\"},{\"name\":\"isBuy\",\"type\":\"bool\",\"internalType\":\"bool\"}]},{\"name\":\"timestamp\",\"type\":\"uint256\",\"internalType\":\"uint256\"},{\"name\":\"operatorSig\",\"type\":\"bytes\",\"internalType\":\"bytes\"}]}],\"outputs\":[],\"stateMutability\":\"nonpayable\"},{\"type\":\"function\",\"name\":\"eip712Domain\",\"inputs\":[],\"outputs\":[{\"name\":\"fields\",\"type\":\"bytes1\",\"internalType\":\"bytes1\"},{\"name\":\"name\",\"type\":\"string\",\"internalType\":\"string\"},{\"name\":\"version\",\"type\":\"string\",\"internalType\":\"string\"},{\"name\":\"chainId\",\"type\":\"uint256\",\"internalType\":\"uint256\"},{\"name\":\"verifyingContract\",\"type\":\"address\",\"internalType\":\"address\"},{\"name\":\"salt\",\"type\":\"bytes32\",\"internalType\":\"bytes32\"},{\"name\":\"extensions\",\"type\":\"uint256[]\",\"internalType\":\"uint256[]\"}],\"stateMutability\":\"view\"},{\"type\":\"function\",\"name\":\"getFeeBalance\",\"inputs\":[{\"name\":\"token\",\"type\":\"address\",\"internalType\":\"address\"}],\"outputs\":[{\"name\":\"\",\"type\":\"uint256\",\"internalType\":\"uint256\"}],\"stateMutability\":\"view\"},{\"type\":\"function\",\"name\":\"owner\",\"inputs\":[],\"outputs\":[{\"name\":\"\",\"type\":\"address\",\"internalType\":\"address\"}],\"stateMutability\":\"view\"},{\"type\":\"function\",\"name\":\"renounceOwnership\",\"inputs\":[],\"outputs\":[],\"stateMutability\":\"nonpayable\"},{\"type\":\"function\",\"name\":\"transferOwnership\",\"inputs\":[{\"name\":\"newOwner\",\"type\":\"address\",\"internalType\":\"address\"}],\"outputs\":[],\"stateMutability\":\"nonpayable\"},{\"type\":\"function\",\"name\":\"updateFeeWallet\",\"inputs\":[{\"name\":\"_newFeeWallet\",\"type\":\"address\",\"internalType\":\"address\"}],\"outputs\":[],\"stateMutability\":\"nonpayable\"},{\"type\":\"function\",\"name\":\"updateOperator\",\"inputs\":[{\"name\":\"_newOperator\",\"type\":\"address\",\"internalType\":\"address\"}],\"outputs\":[],\"stateMutability\":\"nonpayable\"},{\"type\":\"function\",\"name\":\"vault\",\"inputs\":[],\"outputs\":[{\"name\":\"\",\"type\":\"address\",\"internalType\":\"contractVault\"}],\"stateMutability\":\"view\"},{\"type\":\"event\",\"name\":\"BatchSettleEvent\",\"inputs\":[{\"name\":\"batchId\",\"type\":\"bytes32\",\"indexed\":true,\"internalType\":\"bytes32\"},{\"name\":\"count\",\"type\":\"uint256\",\"indexed\":false,\"internalType\":\"uint256\"},{\"name\":\"timestamp\",\"type\":\"uint256\",\"indexed\":false,\"internalType\":\"uint256\"}],\"anonymous\":false},{\"type\":\"event\",\"name\":\"EIP712DomainChanged\",\"inputs\":[],\"anonymous\":false},{\"type\":\"event\",\"name\":\"OwnershipTransferred\",\"inputs\":[{\"name\":\"previousOwner\",\"type\":\"address\",\"indexed\":true,\"internalType\":\"address\"},{\"name\":\"newOwner\",\"type\":\"address\",\"indexed\":true,\"internalType\":\"address\"}],\"anonymous\":false},{\"type\":\"error\",\"name\":\"DuplicatedBatchError\",\"inputs\":[{\"name\":\"batchId\",\"type\":\"bytes32\",\"internalType\":\"bytes32\"}]},{\"type\":\"error\",\"name\":\"DuplicatedBatchTradeError\",\"inputs\":[{\"name\":\"tradeId\",\"type\":\"bytes32\",\"internalType\":\"bytes32\"}]},{\"type\":\"error\",\"name\":\"DuplicatedTradeError\",\"inputs\":[{\"name\":\"tradeId\",\"type\":\"bytes32\",\"internalType\":\"bytes32\"}]},{\"type\":\"error\",\"name\":\"ECDSAInvalidSignature\",\"inputs\":[]},{\"type\":\"error\",\"name\":\"ECDSAInvalidSignatureLength\",\"inputs\":[{\"name\":\"length\",\"type\":\"uint256\",\"internalType\":\"uint256\"}]},{\"type\":\"error\",\"name\":\"ECDSAInvalidSignatureS\",\"inputs\":[{\"name\":\"s\",\"type\":\"bytes32\",\"internalType\":\"bytes32\"}]},{\"type\":\"error\",\"name\":\"InvalidShortString\",\"inputs\":[]},{\"type\":\"error\",\"name\":\"NoAuthError\",\"inputs\":[]},{\"type\":\"error\",\"name\":\"OwnableInvalidOwner\",\"inputs\":[{\"name\":\"owner\",\"type\":\"address\",\"internalType\":\"address\"}]},{\"type\":\"error\",\"name\":\"OwnableUnauthorizedAccount\",\"inputs\":[{\"name\":\"account\",\"type\":\"address\",\"internalType\":\"address\"}]},{\"type\":\"error\",\"name\":\"StringTooLong\",\"inputs\":[{\"name\":\"str\",\"type\":\"string\",\"internalType\":\"string\"}]}]",
}

// SettleABI is the input ABI used to generate the binding from.
// Deprecated: Use SettleMetaData.ABI instead.
var SettleABI = SettleMetaData.ABI

// Settle is an auto generated Go binding around an Ethereum contract.
type Settle struct {
	SettleCaller     // Read-only binding to the contract
	SettleTransactor // Write-only binding to the contract
	SettleFilterer   // Log filterer for contract events
}

// SettleCaller is an auto generated read-only Go binding around an Ethereum contract.
type SettleCaller struct {
	contract *bind.BoundContract // Generic contract wrapper for the low level calls
}

// SettleTransactor is an auto generated write-only Go binding around an Ethereum contract.
type SettleTransactor struct {
	contract *bind.BoundContract // Generic contract wrapper for the low level calls
}

// SettleFilterer is an auto generated log filtering Go binding around an Ethereum contract events.
type SettleFilterer struct {
	contract *bind.BoundContract // Generic contract wrapper for the low level calls
}

// SettleSession is an auto generated Go binding around an Ethereum contract,
// with pre-set call and transact options.
type SettleSession struct {
	Contract     *Settle           // Generic contract binding to set the session for
	CallOpts     bind.CallOpts     // Call options to use throughout this session
	TransactOpts bind.TransactOpts // Transaction auth options to use throughout this session
}

// SettleCallerSession is an auto generated read-only Go binding around an Ethereum contract,
// with pre-set call options.
type SettleCallerSession struct {
	Contract *SettleCaller // Generic contract caller binding to set the session for
	CallOpts bind.CallOpts // Call options to use throughout this session
}

// SettleTransactorSession is an auto generated write-only Go binding around an Ethereum contract,
// with pre-set transact options.
type SettleTransactorSession struct {
	Contract     *SettleTransactor // Generic contract transactor binding to set the session for
	TransactOpts bind.TransactOpts // Transaction auth options to use throughout this session
}

// SettleRaw is an auto generated low-level Go binding around an Ethereum contract.
type SettleRaw struct {
	Contract *Settle // Generic contract binding to access the raw methods on
}

// SettleCallerRaw is an auto generated low-level read-only Go binding around an Ethereum contract.
type SettleCallerRaw struct {
	Contract *SettleCaller // Generic read-only contract binding to access the raw methods on
}

// SettleTransactorRaw is an auto generated low-level write-only Go binding around an Ethereum contract.
type SettleTransactorRaw struct {
	Contract *SettleTransactor // Generic write-only contract binding to access the raw methods on
}

// NewSettle creates a new instance of Settle, bound to a specific deployed contract.
func NewSettle(address common.Address, backend bind.ContractBackend) (*Settle, error) {
	contract, err := bindSettle(address, backend, backend, backend)
	if err != nil {
		return nil, err
	}
	return &Settle{SettleCaller: SettleCaller{contract: contract}, SettleTransactor: SettleTransactor{contract: contract}, SettleFilterer: SettleFilterer{contract: contract}}, nil
}

// NewSettleCaller creates a new read-only instance of Settle, bound to a specific deployed contract.
func NewSettleCaller(address common.Address, caller bind.ContractCaller) (*SettleCaller, error) {
	contract, err := bindSettle(address, caller, nil, nil)
	if err != nil {
		return nil, err
	}
	return &SettleCaller{contract: contract}, nil
}

// NewSettleTransactor creates a new write-only instance of Settle, bound to a specific deployed contract.
func NewSettleTransactor(address common.Address, transactor bind.ContractTransactor) (*SettleTransactor, error) {
	contract, err := bindSettle(address, nil, transactor, nil)
	if err != nil {
		return nil, err
	}
	return &SettleTransactor{contract: contract}, nil
}

// NewSettleFilterer creates a new log filterer instance of Settle, bound to a specific deployed contract.
func NewSettleFilterer(address common.Address, filterer bind.ContractFilterer) (*SettleFilterer, error) {
	contract, err := bindSettle(address, nil, nil, filterer)
	if err != nil {
		return nil, err
	}
	return &SettleFilterer{contract: contract}, nil
}

// bindSettle binds a generic wrapper to an already deployed contract.
func bindSettle(address common.Address, caller bind.ContractCaller, transactor bind.ContractTransactor, filterer bind.ContractFilterer) (*bind.BoundContract, error) {
	parsed, err := SettleMetaData.GetAbi()
	if err != nil {
		return nil, err
	}
	return bind.NewBoundContract(address, *parsed, caller, transactor, filterer), nil
}

// Call invokes the (constant) contract method with params as input values and
// sets the output to result. The result type might be a single field for simple
// returns, a slice of interfaces for anonymous returns and a struct for named
// returns.
func (_Settle *SettleRaw) Call(opts *bind.CallOpts, result *[]interface{}, method string, params ...interface{}) error {
	return _Settle.Contract.SettleCaller.contract.Call(opts, result, method, params...)
}

// Transfer initiates a plain transaction to move funds to the contract, calling
// its default method if one is available.
func (_Settle *SettleRaw) Transfer(opts *bind.TransactOpts) (*types.Transaction, error) {
	return _Settle.Contract.SettleTransactor.contract.Transfer(opts)
}

// Transact invokes the (paid) contract method with params as input values.
func (_Settle *SettleRaw) Transact(opts *bind.TransactOpts, method string, params ...interface{}) (*types.Transaction, error) {
	return _Settle.Contract.SettleTransactor.contract.Transact(opts, method, params...)
}

// Call invokes the (constant) contract method with params as input values and
// sets the output to result. The result type might be a single field for simple
// returns, a slice of interfaces for anonymous returns and a struct for named
// returns.
func (_Settle *SettleCallerRaw) Call(opts *bind.CallOpts, result *[]interface{}, method string, params ...interface{}) error {
	return _Settle.Contract.contract.Call(opts, result, method, params...)
}

// Transfer initiates a plain transaction to move funds to the contract, calling
// its default method if one is available.
func (_Settle *SettleTransactorRaw) Transfer(opts *bind.TransactOpts) (*types.Transaction, error) {
	return _Settle.Contract.contract.Transfer(opts)
}

// Transact invokes the (paid) contract method with params as input values.
func (_Settle *SettleTransactorRaw) Transact(opts *bind.TransactOpts, method string, params ...interface{}) (*types.Transaction, error) {
	return _Settle.Contract.contract.Transact(opts, method, params...)
}

// BATCHTYPEHASH is a free data retrieval call binding the contract method 0xb7848f32.
//
// Solidity: function BATCH_TYPEHASH() view returns(bytes32)
func (_Settle *SettleCaller) BATCHTYPEHASH(opts *bind.CallOpts) ([32]byte, error) {
	var out []interface{}
	err := _Settle.contract.Call(opts, &out, "BATCH_TYPEHASH")

	if err != nil {
		return *new([32]byte), err
	}

	out0 := *abi.ConvertType(out[0], new([32]byte)).(*[32]byte)

	return out0, err

}

// BATCHTYPEHASH is a free data retrieval call binding the contract method 0xb7848f32.
//
// Solidity: function BATCH_TYPEHASH() view returns(bytes32)
func (_Settle *SettleSession) BATCHTYPEHASH() ([32]byte, error) {
	return _Settle.Contract.BATCHTYPEHASH(&_Settle.CallOpts)
}

// BATCHTYPEHASH is a free data retrieval call binding the contract method 0xb7848f32.
//
// Solidity: function BATCH_TYPEHASH() view returns(bytes32)
func (_Settle *SettleCallerSession) BATCHTYPEHASH() ([32]byte, error) {
	return _Settle.Contract.BATCHTYPEHASH(&_Settle.CallOpts)
}

// TRADETYPEHASH is a free data retrieval call binding the contract method 0x2bba58ac.
//
// Solidity: function TRADE_TYPEHASH() view returns(bytes32)
func (_Settle *SettleCaller) TRADETYPEHASH(opts *bind.CallOpts) ([32]byte, error) {
	var out []interface{}
	err := _Settle.contract.Call(opts, &out, "TRADE_TYPEHASH")

	if err != nil {
		return *new([32]byte), err
	}

	out0 := *abi.ConvertType(out[0], new([32]byte)).(*[32]byte)

	return out0, err

}

// TRADETYPEHASH is a free data retrieval call binding the contract method 0x2bba58ac.
//
// Solidity: function TRADE_TYPEHASH() view returns(bytes32)
func (_Settle *SettleSession) TRADETYPEHASH() ([32]byte, error) {
	return _Settle.Contract.TRADETYPEHASH(&_Settle.CallOpts)
}

// TRADETYPEHASH is a free data retrieval call binding the contract method 0x2bba58ac.
//
// Solidity: function TRADE_TYPEHASH() view returns(bytes32)
func (_Settle *SettleCallerSession) TRADETYPEHASH() ([32]byte, error) {
	return _Settle.Contract.TRADETYPEHASH(&_Settle.CallOpts)
}

// Eip712Domain is a free data retrieval call binding the contract method 0x84b0196e.
//
// Solidity: function eip712Domain() view returns(bytes1 fields, string name, string version, uint256 chainId, address verifyingContract, bytes32 salt, uint256[] extensions)
func (_Settle *SettleCaller) Eip712Domain(opts *bind.CallOpts) (struct {
	Fields            [1]byte
	Name              string
	Version           string
	ChainId           *big.Int
	VerifyingContract common.Address
	Salt              [32]byte
	Extensions        []*big.Int
}, error) {
	var out []interface{}
	err := _Settle.contract.Call(opts, &out, "eip712Domain")

	outstruct := new(struct {
		Fields            [1]byte
		Name              string
		Version           string
		ChainId           *big.Int
		VerifyingContract common.Address
		Salt              [32]byte
		Extensions        []*big.Int
	})
	if err != nil {
		return *outstruct, err
	}

	outstruct.Fields = *abi.ConvertType(out[0], new([1]byte)).(*[1]byte)
	outstruct.Name = *abi.ConvertType(out[1], new(string)).(*string)
	outstruct.Version = *abi.ConvertType(out[2], new(string)).(*string)
	outstruct.ChainId = *abi.ConvertType(out[3], new(*big.Int)).(**big.Int)
	outstruct.VerifyingContract = *abi.ConvertType(out[4], new(common.Address)).(*common.Address)
	outstruct.Salt = *abi.ConvertType(out[5], new([32]byte)).(*[32]byte)
	outstruct.Extensions = *abi.ConvertType(out[6], new([]*big.Int)).(*[]*big.Int)

	return *outstruct, err

}

// Eip712Domain is a free data retrieval call binding the contract method 0x84b0196e.
//
// Solidity: function eip712Domain() view returns(bytes1 fields, string name, string version, uint256 chainId, address verifyingContract, bytes32 salt, uint256[] extensions)
func (_Settle *SettleSession) Eip712Domain() (struct {
	Fields            [1]byte
	Name              string
	Version           string
	ChainId           *big.Int
	VerifyingContract common.Address
	Salt              [32]byte
	Extensions        []*big.Int
}, error) {
	return _Settle.Contract.Eip712Domain(&_Settle.CallOpts)
}

// Eip712Domain is a free data retrieval call binding the contract method 0x84b0196e.
//
// Solidity: function eip712Domain() view returns(bytes1 fields, string name, string version, uint256 chainId, address verifyingContract, bytes32 salt, uint256[] extensions)
func (_Settle *SettleCallerSession) Eip712Domain() (struct {
	Fields            [1]byte
	Name              string
	Version           string
	ChainId           *big.Int
	VerifyingContract common.Address
	Salt              [32]byte
	Extensions        []*big.Int
}, error) {
	return _Settle.Contract.Eip712Domain(&_Settle.CallOpts)
}

// GetFeeBalance is a free data retrieval call binding the contract method 0xc78f6803.
//
// Solidity: function getFeeBalance(address token) view returns(uint256)
func (_Settle *SettleCaller) GetFeeBalance(opts *bind.CallOpts, token common.Address) (*big.Int, error) {
	var out []interface{}
	err := _Settle.contract.Call(opts, &out, "getFeeBalance", token)

	if err != nil {
		return *new(*big.Int), err
	}

	out0 := *abi.ConvertType(out[0], new(*big.Int)).(**big.Int)

	return out0, err

}

// GetFeeBalance is a free data retrieval call binding the contract method 0xc78f6803.
//
// Solidity: function getFeeBalance(address token) view returns(uint256)
func (_Settle *SettleSession) GetFeeBalance(token common.Address) (*big.Int, error) {
	return _Settle.Contract.GetFeeBalance(&_Settle.CallOpts, token)
}

// GetFeeBalance is a free data retrieval call binding the contract method 0xc78f6803.
//
// Solidity: function getFeeBalance(address token) view returns(uint256)
func (_Settle *SettleCallerSession) GetFeeBalance(token common.Address) (*big.Int, error) {
	return _Settle.Contract.GetFeeBalance(&_Settle.CallOpts, token)
}

// Owner is a free data retrieval call binding the contract method 0x8da5cb5b.
//
// Solidity: function owner() view returns(address)
func (_Settle *SettleCaller) Owner(opts *bind.CallOpts) (common.Address, error) {
	var out []interface{}
	err := _Settle.contract.Call(opts, &out, "owner")

	if err != nil {
		return *new(common.Address), err
	}

	out0 := *abi.ConvertType(out[0], new(common.Address)).(*common.Address)

	return out0, err

}

// Owner is a free data retrieval call binding the contract method 0x8da5cb5b.
//
// Solidity: function owner() view returns(address)
func (_Settle *SettleSession) Owner() (common.Address, error) {
	return _Settle.Contract.Owner(&_Settle.CallOpts)
}

// Owner is a free data retrieval call binding the contract method 0x8da5cb5b.
//
// Solidity: function owner() view returns(address)
func (_Settle *SettleCallerSession) Owner() (common.Address, error) {
	return _Settle.Contract.Owner(&_Settle.CallOpts)
}

// Vault is a free data retrieval call binding the contract method 0xfbfa77cf.
//
// Solidity: function vault() view returns(address)
func (_Settle *SettleCaller) Vault(opts *bind.CallOpts) (common.Address, error) {
	var out []interface{}
	err := _Settle.contract.Call(opts, &out, "vault")

	if err != nil {
		return *new(common.Address), err
	}

	out0 := *abi.ConvertType(out[0], new(common.Address)).(*common.Address)

	return out0, err

}

// Vault is a free data retrieval call binding the contract method 0xfbfa77cf.
//
// Solidity: function vault() view returns(address)
func (_Settle *SettleSession) Vault() (common.Address, error) {
	return _Settle.Contract.Vault(&_Settle.CallOpts)
}

// Vault is a free data retrieval call binding the contract method 0xfbfa77cf.
//
// Solidity: function vault() view returns(address)
func (_Settle *SettleCallerSession) Vault() (common.Address, error) {
	return _Settle.Contract.Vault(&_Settle.CallOpts)
}

// BatchSettle is a paid mutator transaction binding the contract method 0xe516f7f5.
//
// Solidity: function batchSettle((bytes32,(bytes32,address,address,address,address,uint256,uint256,uint256,uint256,bool)[],uint256,bytes) _batch) returns()
func (_Settle *SettleTransactor) BatchSettle(opts *bind.TransactOpts, _batch SettleSettlementBatch) (*types.Transaction, error) {
	return _Settle.contract.Transact(opts, "batchSettle", _batch)
}

// BatchSettle is a paid mutator transaction binding the contract method 0xe516f7f5.
//
// Solidity: function batchSettle((bytes32,(bytes32,address,address,address,address,uint256,uint256,uint256,uint256,bool)[],uint256,bytes) _batch) returns()
func (_Settle *SettleSession) BatchSettle(_batch SettleSettlementBatch) (*types.Transaction, error) {
	return _Settle.Contract.BatchSettle(&_Settle.TransactOpts, _batch)
}

// BatchSettle is a paid mutator transaction binding the contract method 0xe516f7f5.
//
// Solidity: function batchSettle((bytes32,(bytes32,address,address,address,address,uint256,uint256,uint256,uint256,bool)[],uint256,bytes) _batch) returns()
func (_Settle *SettleTransactorSession) BatchSettle(_batch SettleSettlementBatch) (*types.Transaction, error) {
	return _Settle.Contract.BatchSettle(&_Settle.TransactOpts, _batch)
}

// RenounceOwnership is a paid mutator transaction binding the contract method 0x715018a6.
//
// Solidity: function renounceOwnership() returns()
func (_Settle *SettleTransactor) RenounceOwnership(opts *bind.TransactOpts) (*types.Transaction, error) {
	return _Settle.contract.Transact(opts, "renounceOwnership")
}

// RenounceOwnership is a paid mutator transaction binding the contract method 0x715018a6.
//
// Solidity: function renounceOwnership() returns()
func (_Settle *SettleSession) RenounceOwnership() (*types.Transaction, error) {
	return _Settle.Contract.RenounceOwnership(&_Settle.TransactOpts)
}

// RenounceOwnership is a paid mutator transaction binding the contract method 0x715018a6.
//
// Solidity: function renounceOwnership() returns()
func (_Settle *SettleTransactorSession) RenounceOwnership() (*types.Transaction, error) {
	return _Settle.Contract.RenounceOwnership(&_Settle.TransactOpts)
}

// TransferOwnership is a paid mutator transaction binding the contract method 0xf2fde38b.
//
// Solidity: function transferOwnership(address newOwner) returns()
func (_Settle *SettleTransactor) TransferOwnership(opts *bind.TransactOpts, newOwner common.Address) (*types.Transaction, error) {
	return _Settle.contract.Transact(opts, "transferOwnership", newOwner)
}

// TransferOwnership is a paid mutator transaction binding the contract method 0xf2fde38b.
//
// Solidity: function transferOwnership(address newOwner) returns()
func (_Settle *SettleSession) TransferOwnership(newOwner common.Address) (*types.Transaction, error) {
	return _Settle.Contract.TransferOwnership(&_Settle.TransactOpts, newOwner)
}

// TransferOwnership is a paid mutator transaction binding the contract method 0xf2fde38b.
//
// Solidity: function transferOwnership(address newOwner) returns()
func (_Settle *SettleTransactorSession) TransferOwnership(newOwner common.Address) (*types.Transaction, error) {
	return _Settle.Contract.TransferOwnership(&_Settle.TransactOpts, newOwner)
}

// UpdateFeeWallet is a paid mutator transaction binding the contract method 0x66718524.
//
// Solidity: function updateFeeWallet(address _newFeeWallet) returns()
func (_Settle *SettleTransactor) UpdateFeeWallet(opts *bind.TransactOpts, _newFeeWallet common.Address) (*types.Transaction, error) {
	return _Settle.contract.Transact(opts, "updateFeeWallet", _newFeeWallet)
}

// UpdateFeeWallet is a paid mutator transaction binding the contract method 0x66718524.
//
// Solidity: function updateFeeWallet(address _newFeeWallet) returns()
func (_Settle *SettleSession) UpdateFeeWallet(_newFeeWallet common.Address) (*types.Transaction, error) {
	return _Settle.Contract.UpdateFeeWallet(&_Settle.TransactOpts, _newFeeWallet)
}

// UpdateFeeWallet is a paid mutator transaction binding the contract method 0x66718524.
//
// Solidity: function updateFeeWallet(address _newFeeWallet) returns()
func (_Settle *SettleTransactorSession) UpdateFeeWallet(_newFeeWallet common.Address) (*types.Transaction, error) {
	return _Settle.Contract.UpdateFeeWallet(&_Settle.TransactOpts, _newFeeWallet)
}

// UpdateOperator is a paid mutator transaction binding the contract method 0xac7475ed.
//
// Solidity: function updateOperator(address _newOperator) returns()
func (_Settle *SettleTransactor) UpdateOperator(opts *bind.TransactOpts, _newOperator common.Address) (*types.Transaction, error) {
	return _Settle.contract.Transact(opts, "updateOperator", _newOperator)
}

// UpdateOperator is a paid mutator transaction binding the contract method 0xac7475ed.
//
// Solidity: function updateOperator(address _newOperator) returns()
func (_Settle *SettleSession) UpdateOperator(_newOperator common.Address) (*types.Transaction, error) {
	return _Settle.Contract.UpdateOperator(&_Settle.TransactOpts, _newOperator)
}

// UpdateOperator is a paid mutator transaction binding the contract method 0xac7475ed.
//
// Solidity: function updateOperator(address _newOperator) returns()
func (_Settle *SettleTransactorSession) UpdateOperator(_newOperator common.Address) (*types.Transaction, error) {
	return _Settle.Contract.UpdateOperator(&_Settle.TransactOpts, _newOperator)
}

// SettleBatchSettleEventIterator is returned from FilterBatchSettleEvent and is used to iterate over the raw logs and unpacked data for BatchSettleEvent events raised by the Settle contract.
type SettleBatchSettleEventIterator struct {
	Event *SettleBatchSettleEvent // Event containing the contract specifics and raw log

	contract *bind.BoundContract // Generic contract to use for unpacking event data
	event    string              // Event name to use for unpacking event data

	logs chan types.Log        // Log channel receiving the found contract events
	sub  ethereum.Subscription // Subscription for errors, completion and termination
	done bool                  // Whether the subscription completed delivering logs
	fail error                 // Occurred error to stop iteration
}

// Next advances the iterator to the subsequent event, returning whether there
// are any more events found. In case of a retrieval or parsing error, false is
// returned and Error() can be queried for the exact failure.
func (it *SettleBatchSettleEventIterator) Next() bool {
	// If the iterator failed, stop iterating
	if it.fail != nil {
		return false
	}
	// If the iterator completed, deliver directly whatever's available
	if it.done {
		select {
		case log := <-it.logs:
			it.Event = new(SettleBatchSettleEvent)
			if err := it.contract.UnpackLog(it.Event, it.event, log); err != nil {
				it.fail = err
				return false
			}
			it.Event.Raw = log
			return true

		default:
			return false
		}
	}
	// Iterator still in progress, wait for either a data or an error event
	select {
	case log := <-it.logs:
		it.Event = new(SettleBatchSettleEvent)
		if err := it.contract.UnpackLog(it.Event, it.event, log); err != nil {
			it.fail = err
			return false
		}
		it.Event.Raw = log
		return true

	case err := <-it.sub.Err():
		it.done = true
		it.fail = err
		return it.Next()
	}
}

// Error returns any retrieval or parsing error occurred during filtering.
func (it *SettleBatchSettleEventIterator) Error() error {
	return it.fail
}

// Close terminates the iteration process, releasing any pending underlying
// resources.
func (it *SettleBatchSettleEventIterator) Close() error {
	it.sub.Unsubscribe()
	return nil
}

// SettleBatchSettleEvent represents a BatchSettleEvent event raised by the Settle contract.
type SettleBatchSettleEvent struct {
	BatchId   [32]byte
	Count     *big.Int
	Timestamp *big.Int
	Raw       types.Log // Blockchain specific contextual infos
}

// FilterBatchSettleEvent is a free log retrieval operation binding the contract event 0xbc7988d660f3459f13369dd5b57b5f8f63d633e5deebef6bdc27b71204cbf8e5.
//
// Solidity: event BatchSettleEvent(bytes32 indexed batchId, uint256 count, uint256 timestamp)
func (_Settle *SettleFilterer) FilterBatchSettleEvent(opts *bind.FilterOpts, batchId [][32]byte) (*SettleBatchSettleEventIterator, error) {

	var batchIdRule []interface{}
	for _, batchIdItem := range batchId {
		batchIdRule = append(batchIdRule, batchIdItem)
	}

	logs, sub, err := _Settle.contract.FilterLogs(opts, "BatchSettleEvent", batchIdRule)
	if err != nil {
		return nil, err
	}
	return &SettleBatchSettleEventIterator{contract: _Settle.contract, event: "BatchSettleEvent", logs: logs, sub: sub}, nil
}

// WatchBatchSettleEvent is a free log subscription operation binding the contract event 0xbc7988d660f3459f13369dd5b57b5f8f63d633e5deebef6bdc27b71204cbf8e5.
//
// Solidity: event BatchSettleEvent(bytes32 indexed batchId, uint256 count, uint256 timestamp)
func (_Settle *SettleFilterer) WatchBatchSettleEvent(opts *bind.WatchOpts, sink chan<- *SettleBatchSettleEvent, batchId [][32]byte) (event.Subscription, error) {

	var batchIdRule []interface{}
	for _, batchIdItem := range batchId {
		batchIdRule = append(batchIdRule, batchIdItem)
	}

	logs, sub, err := _Settle.contract.WatchLogs(opts, "BatchSettleEvent", batchIdRule)
	if err != nil {
		return nil, err
	}
	return event.NewSubscription(func(quit <-chan struct{}) error {
		defer sub.Unsubscribe()
		for {
			select {
			case log := <-logs:
				// New log arrived, parse the event and forward to the user
				event := new(SettleBatchSettleEvent)
				if err := _Settle.contract.UnpackLog(event, "BatchSettleEvent", log); err != nil {
					// If the signature doesn't match, skip this log.
					if errors.Is(err, bind.ErrEventSignatureMismatch) {
						continue
					}
					return err
				}
				event.Raw = log

				select {
				case sink <- event:
				case err := <-sub.Err():
					return err
				case <-quit:
					return nil
				}
			case err := <-sub.Err():
				return err
			case <-quit:
				return nil
			}
		}
	}), nil
}

// ParseBatchSettleEvent is a log parse operation binding the contract event 0xbc7988d660f3459f13369dd5b57b5f8f63d633e5deebef6bdc27b71204cbf8e5.
//
// Solidity: event BatchSettleEvent(bytes32 indexed batchId, uint256 count, uint256 timestamp)
func (_Settle *SettleFilterer) ParseBatchSettleEvent(log types.Log) (*SettleBatchSettleEvent, error) {
	event := new(SettleBatchSettleEvent)
	if err := _Settle.contract.UnpackLog(event, "BatchSettleEvent", log); err != nil {
		return nil, err
	}
	event.Raw = log
	return event, nil
}

// SettleEIP712DomainChangedIterator is returned from FilterEIP712DomainChanged and is used to iterate over the raw logs and unpacked data for EIP712DomainChanged events raised by the Settle contract.
type SettleEIP712DomainChangedIterator struct {
	Event *SettleEIP712DomainChanged // Event containing the contract specifics and raw log

	contract *bind.BoundContract // Generic contract to use for unpacking event data
	event    string              // Event name to use for unpacking event data

	logs chan types.Log        // Log channel receiving the found contract events
	sub  ethereum.Subscription // Subscription for errors, completion and termination
	done bool                  // Whether the subscription completed delivering logs
	fail error                 // Occurred error to stop iteration
}

// Next advances the iterator to the subsequent event, returning whether there
// are any more events found. In case of a retrieval or parsing error, false is
// returned and Error() can be queried for the exact failure.
func (it *SettleEIP712DomainChangedIterator) Next() bool {
	// If the iterator failed, stop iterating
	if it.fail != nil {
		return false
	}
	// If the iterator completed, deliver directly whatever's available
	if it.done {
		select {
		case log := <-it.logs:
			it.Event = new(SettleEIP712DomainChanged)
			if err := it.contract.UnpackLog(it.Event, it.event, log); err != nil {
				it.fail = err
				return false
			}
			it.Event.Raw = log
			return true

		default:
			return false
		}
	}
	// Iterator still in progress, wait for either a data or an error event
	select {
	case log := <-it.logs:
		it.Event = new(SettleEIP712DomainChanged)
		if err := it.contract.UnpackLog(it.Event, it.event, log); err != nil {
			it.fail = err
			return false
		}
		it.Event.Raw = log
		return true

	case err := <-it.sub.Err():
		it.done = true
		it.fail = err
		return it.Next()
	}
}

// Error returns any retrieval or parsing error occurred during filtering.
func (it *SettleEIP712DomainChangedIterator) Error() error {
	return it.fail
}

// Close terminates the iteration process, releasing any pending underlying
// resources.
func (it *SettleEIP712DomainChangedIterator) Close() error {
	it.sub.Unsubscribe()
	return nil
}

// SettleEIP712DomainChanged represents a EIP712DomainChanged event raised by the Settle contract.
type SettleEIP712DomainChanged struct {
	Raw types.Log // Blockchain specific contextual infos
}

// FilterEIP712DomainChanged is a free log retrieval operation binding the contract event 0x0a6387c9ea3628b88a633bb4f3b151770f70085117a15f9bf3787cda53f13d31.
//
// Solidity: event EIP712DomainChanged()
func (_Settle *SettleFilterer) FilterEIP712DomainChanged(opts *bind.FilterOpts) (*SettleEIP712DomainChangedIterator, error) {

	logs, sub, err := _Settle.contract.FilterLogs(opts, "EIP712DomainChanged")
	if err != nil {
		return nil, err
	}
	return &SettleEIP712DomainChangedIterator{contract: _Settle.contract, event: "EIP712DomainChanged", logs: logs, sub: sub}, nil
}

// WatchEIP712DomainChanged is a free log subscription operation binding the contract event 0x0a6387c9ea3628b88a633bb4f3b151770f70085117a15f9bf3787cda53f13d31.
//
// Solidity: event EIP712DomainChanged()
func (_Settle *SettleFilterer) WatchEIP712DomainChanged(opts *bind.WatchOpts, sink chan<- *SettleEIP712DomainChanged) (event.Subscription, error) {

	logs, sub, err := _Settle.contract.WatchLogs(opts, "EIP712DomainChanged")
	if err != nil {
		return nil, err
	}
	return event.NewSubscription(func(quit <-chan struct{}) error {
		defer sub.Unsubscribe()
		for {
			select {
			case log := <-logs:
				// New log arrived, parse the event and forward to the user
				event := new(SettleEIP712DomainChanged)
				if err := _Settle.contract.UnpackLog(event, "EIP712DomainChanged", log); err != nil {
					// If the signature doesn't match, skip this log.
					if errors.Is(err, bind.ErrEventSignatureMismatch) {
						continue
					}
					return err
				}
				event.Raw = log

				select {
				case sink <- event:
				case err := <-sub.Err():
					return err
				case <-quit:
					return nil
				}
			case err := <-sub.Err():
				return err
			case <-quit:
				return nil
			}
		}
	}), nil
}

// ParseEIP712DomainChanged is a log parse operation binding the contract event 0x0a6387c9ea3628b88a633bb4f3b151770f70085117a15f9bf3787cda53f13d31.
//
// Solidity: event EIP712DomainChanged()
func (_Settle *SettleFilterer) ParseEIP712DomainChanged(log types.Log) (*SettleEIP712DomainChanged, error) {
	event := new(SettleEIP712DomainChanged)
	if err := _Settle.contract.UnpackLog(event, "EIP712DomainChanged", log); err != nil {
		return nil, err
	}
	event.Raw = log
	return event, nil
}

// SettleOwnershipTransferredIterator is returned from FilterOwnershipTransferred and is used to iterate over the raw logs and unpacked data for OwnershipTransferred events raised by the Settle contract.
type SettleOwnershipTransferredIterator struct {
	Event *SettleOwnershipTransferred // Event containing the contract specifics and raw log

	contract *bind.BoundContract // Generic contract to use for unpacking event data
	event    string              // Event name to use for unpacking event data

	logs chan types.Log        // Log channel receiving the found contract events
	sub  ethereum.Subscription // Subscription for errors, completion and termination
	done bool                  // Whether the subscription completed delivering logs
	fail error                 // Occurred error to stop iteration
}

// Next advances the iterator to the subsequent event, returning whether there
// are any more events found. In case of a retrieval or parsing error, false is
// returned and Error() can be queried for the exact failure.
func (it *SettleOwnershipTransferredIterator) Next() bool {
	// If the iterator failed, stop iterating
	if it.fail != nil {
		return false
	}
	// If the iterator completed, deliver directly whatever's available
	if it.done {
		select {
		case log := <-it.logs:
			it.Event = new(SettleOwnershipTransferred)
			if err := it.contract.UnpackLog(it.Event, it.event, log); err != nil {
				it.fail = err
				return false
			}
			it.Event.Raw = log
			return true

		default:
			return false
		}
	}
	// Iterator still in progress, wait for either a data or an error event
	select {
	case log := <-it.logs:
		it.Event = new(SettleOwnershipTransferred)
		if err := it.contract.UnpackLog(it.Event, it.event, log); err != nil {
			it.fail = err
			return false
		}
		it.Event.Raw = log
		return true

	case err := <-it.sub.Err():
		it.done = true
		it.fail = err
		return it.Next()
	}
}

// Error returns any retrieval or parsing error occurred during filtering.
func (it *SettleOwnershipTransferredIterator) Error() error {
	return it.fail
}

// Close terminates the iteration process, releasing any pending underlying
// resources.
func (it *SettleOwnershipTransferredIterator) Close() error {
	it.sub.Unsubscribe()
	return nil
}

// SettleOwnershipTransferred represents a OwnershipTransferred event raised by the Settle contract.
type SettleOwnershipTransferred struct {
	PreviousOwner common.Address
	NewOwner      common.Address
	Raw           types.Log // Blockchain specific contextual infos
}

// FilterOwnershipTransferred is a free log retrieval operation binding the contract event 0x8be0079c531659141344cd1fd0a4f28419497f9722a3daafe3b4186f6b6457e0.
//
// Solidity: event OwnershipTransferred(address indexed previousOwner, address indexed newOwner)
func (_Settle *SettleFilterer) FilterOwnershipTransferred(opts *bind.FilterOpts, previousOwner []common.Address, newOwner []common.Address) (*SettleOwnershipTransferredIterator, error) {

	var previousOwnerRule []interface{}
	for _, previousOwnerItem := range previousOwner {
		previousOwnerRule = append(previousOwnerRule, previousOwnerItem)
	}
	var newOwnerRule []interface{}
	for _, newOwnerItem := range newOwner {
		newOwnerRule = append(newOwnerRule, newOwnerItem)
	}

	logs, sub, err := _Settle.contract.FilterLogs(opts, "OwnershipTransferred", previousOwnerRule, newOwnerRule)
	if err != nil {
		return nil, err
	}
	return &SettleOwnershipTransferredIterator{contract: _Settle.contract, event: "OwnershipTransferred", logs: logs, sub: sub}, nil
}

// WatchOwnershipTransferred is a free log subscription operation binding the contract event 0x8be0079c531659141344cd1fd0a4f28419497f9722a3daafe3b4186f6b6457e0.
//
// Solidity: event OwnershipTransferred(address indexed previousOwner, address indexed newOwner)
func (_Settle *SettleFilterer) WatchOwnershipTransferred(opts *bind.WatchOpts, sink chan<- *SettleOwnershipTransferred, previousOwner []common.Address, newOwner []common.Address) (event.Subscription, error) {

	var previousOwnerRule []interface{}
	for _, previousOwnerItem := range previousOwner {
		previousOwnerRule = append(previousOwnerRule, previousOwnerItem)
	}
	var newOwnerRule []interface{}
	for _, newOwnerItem := range newOwner {
		newOwnerRule = append(newOwnerRule, newOwnerItem)
	}

	logs, sub, err := _Settle.contract.WatchLogs(opts, "OwnershipTransferred", previousOwnerRule, newOwnerRule)
	if err != nil {
		return nil, err
	}
	return event.NewSubscription(func(quit <-chan struct{}) error {
		defer sub.Unsubscribe()
		for {
			select {
			case log := <-logs:
				// New log arrived, parse the event and forward to the user
				event := new(SettleOwnershipTransferred)
				if err := _Settle.contract.UnpackLog(event, "OwnershipTransferred", log); err != nil {
					// If the signature doesn't match, skip this log.
					if errors.Is(err, bind.ErrEventSignatureMismatch) {
						continue
					}
					return err
				}
				event.Raw = log

				select {
				case sink <- event:
				case err := <-sub.Err():
					return err
				case <-quit:
					return nil
				}
			case err := <-sub.Err():
				return err
			case <-quit:
				return nil
			}
		}
	}), nil
}

// ParseOwnershipTransferred is a log parse operation binding the contract event 0x8be0079c531659141344cd1fd0a4f28419497f9722a3daafe3b4186f6b6457e0.
//
// Solidity: event OwnershipTransferred(address indexed previousOwner, address indexed newOwner)
func (_Settle *SettleFilterer) ParseOwnershipTransferred(log types.Log) (*SettleOwnershipTransferred, error) {
	event := new(SettleOwnershipTransferred)
	if err := _Settle.contract.UnpackLog(event, "OwnershipTransferred", log); err != nil {
		return nil, err
	}
	event.Raw = log
	return event, nil
}
